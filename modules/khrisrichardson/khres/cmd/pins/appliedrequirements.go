// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/pins/internal/dagger"
	gogenerate "dagger/pins/internal/dagger/clients/go-generate"
	"dagger/pins/updates"
)

// applyRequirementsFiles is what ApplyRequirements reads: every file, since go mod tidy
// reads the packages of each Go module.
var applyRequirementsFiles = declaration.Files{
	Inputs: declaration.AllFiles, DaggerModules: true, Network: true,
}

// ApplyRequirements moves the modules that the workspace's go.mod files require directly
// to the versions a lookup report offers.
//
// The report is the one lookup-requirements writes. Each requirement is judged as apply
// judges a pin: it moves to the newest version offered that update-policy.yaml allows, once
// Go lists that version, and it waits for one the report holds back. Go then moves them,
// tidies every module and sets its go directive, as go-generate/update does, and
// dagger.io/dagger follows dagger.toml's targetVersion.
//
// A module that moves may require another at a newer version than that one is to be at, as
// one that is held. Then nothing moves, and Reason names both.
//
// A private module, one that GOPRIVATE of update-policy.yaml's env names, stays too:
// something else moves it, and no public host is asked about it. The others are read where
// GOPROXY there says, and a note of the receipt says so when GOSUMDB there is off.
// +cache="session"
func (p *Pins) ApplyRequirements(
	ctx context.Context,
	ws *dagger.Workspace,
	// Renovate's report.json.
	report *dagger.File,
) (*Applied, error) {
	source := applyRequirementsFiles.Source(ws)

	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("pins apply-requirements", version)

	moves, changes, err := p.moveRequirements(ctx, source, report)
	if err == nil {
		err = noteUnverified(ctx, run, treedirectory.Tree{Directory: source})
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	receive(run, &moves.Result)
	outcome.Record(ctx, run)

	return appliedOf(run, &moves.Result, changes)
}

// moveRequirements returns what becomes of source's requirements by report, and the
// changes that move them, which are none when one strayed.
func (p *Pins) moveRequirements(
	ctx context.Context, source *dagger.Directory, report *dagger.File,
) (*pinsapply.RequirementMoves, *dagger.Changeset, error) {
	text, err := report.Contents(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read the report: %w", err)
	}

	tree := treedirectory.Tree{Directory: source}

	required, targeted, err := required(ctx, tree)
	if err != nil {
		return nil, nil, err
	}

	ask, err := p.requirementLookups(ctx, tree, required, targeted)
	if err != nil {
		return nil, nil, err
	}

	moves, err := pinsapply.Requirements(ctx, tree, text, ask)
	if err != nil {
		return nil, nil, err
	}

	none := source.Changes(source)
	if len(moves.Moved) == 0 {
		return moves, none, nil
	}

	moved := make([]string, len(moves.Moved))
	for i := range moves.Moved {
		m := &moves.Moved[i]
		moved[i] = path.Dir(m.File) + " " + m.Module + "@" + m.Version
	}

	changes, err := gogenerate.New(gogenerate.GoGenerateOpts{PrivateModules: p.PrivateModules}).
		MoveTo(source, moved).Sync(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("move the requirements: %w", err)
	}

	strayed, err := p.refuseStrayed(ctx, moves, changes.After(), targeted)
	if err != nil || strayed {
		return moves, none, err
	}

	return moves, changes, nil
}

// requirementLookups returns what judges required, the direct requirements of source, of
// which targeted says that dagger.toml names the release of Dagger's Go SDK.
func (p *Pins) requirementLookups(
	ctx context.Context, source treedirectory.Tree, required []requirements.Requirement,
	targeted bool,
) (*pinsapply.Lookups, error) {
	now := time.Now()

	outside, err := updates.OutsideRequired(ctx, source, now)
	if err != nil {
		return nil, err
	}

	approval, err := updates.Approval(ctx, source, now)
	if err != nil {
		return nil, err
	}

	skipped, err := updates.Skipped(ctx, source, now)
	if err != nil {
		return nil, err
	}

	group, oneVersion, err := updates.Groups(
		ctx, source, now, p.OneVersionGroups, p.AnyVersionGroups)
	if err != nil {
		return nil, err
	}

	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	rules = rules.On(now)

	listed, err := p.listVersions(ctx, requirementPins(required, targeted, rules), rules, now)
	if err != nil {
		return nil, err
	}

	return &pinsapply.Lookups{
		Group: group, OneVersion: oneVersion, Approval: approval, Skipped: skipped,
		Outside:  outside,
		Versions: map[string]pinsapply.ReadVersion{"pkg:golang/": listedVersion(listed)},
	}, nil
}

// listedVersion returns what says how a version of a module stands by listed, what Go
// lists of each. A module is named as a purl names it, in lower case.
func listedVersion(listed map[string]*requirements.Versions) pinsapply.ReadVersion {
	named := make(map[string]*requirements.Versions, len(listed))
	for module, versions := range listed {
		named[strings.ToLower(module)] = versions
	}

	return func(_ context.Context, name, version string) (pinsapply.Standing, error) {
		switch of := named[name]; {
		case of == nil:
			return pinsapply.Standing{}, errUnlisted
		case of.Err != nil:
			return pinsapply.Standing{}, of.Err
		case !of.Has(version):
			return pinsapply.Standing{
				Missing: "go list does not name it, as it does not one that was withdrawn",
			}, nil
		}

		return pinsapply.Standing{}, nil
	}
}

// refuseStrayed refuses in moves each requirement of after, the workspace once they moved,
// that is at another version than moves has it at, naming what requires it there, and
// reports whether there is one.
func (p *Pins) refuseStrayed(
	ctx context.Context, moves *pinsapply.RequirementMoves, after *dagger.Directory,
	targeted bool,
) (bool, error) {
	now, err := requirements.Read(ctx, treedirectory.Tree{Directory: after})
	if err != nil {
		return false, err
	}

	rules, err := policy.Stated(ctx, treedirectory.Tree{Directory: after})
	if err != nil {
		return false, err
	}

	refused := false
	graphs := map[string]string{}

	strayed := moves.Strayed(now)
	for i := range strayed {
		s := &strayed[i]
		// go-generate moves it to the release dagger.toml names.
		if targeted && s.Module == daggerSDK {
			continue
		}

		graph, ok := graphs[s.File]
		if !ok {
			graph, err = p.toolchain(after, rules).
				WithWorkDir(path.Dir(s.File)).Ctr().
				WithEnvVariable("GOWORK", "off").
				WithExec([]string{goCommand, "mod", "graph"}).
				Stdout(ctx)
			if err != nil {
				return false, fmt.Errorf("find what requires %s: %w", s.Module, err)
			}

			graphs[s.File] = graph
		}

		moves.Refuse(s, requirements.RequiredBy(graph, s.Module, s.Version))

		refused = true
	}

	return refused, nil
}
