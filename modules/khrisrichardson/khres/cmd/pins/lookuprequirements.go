// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsrenovate "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/pins/internal/dagger"
	"dagger/pins/lookups"
	"dagger/pins/updates"
)

// daggerSDK is the module path of Dagger's Go SDK, which moves with dagger.toml.
const daggerSDK = "dagger.io/dagger"

// goCommand is the Go command, run in the pinned Go container.
const goCommand = "go"

// LookupRequirements reports, for every module a go.mod of the workspace requires
// directly, whether it is current, and changes nothing.
//
// Renovate looks them up, each held to what update-policy.yaml says of it: a rule names a
// module by its purl, as pkg:golang/golang.org/x/mod. The report is Renovate's
// report.json, with the requirements of each go.mod under that file, as Renovate's own
// has them. A new major version is held, since it is another module by another path, and
// so is a version its authors withdrew, which Go does not list. A requirement that a
// replace directive reads from elsewhere is skipped, as is Dagger's Go SDK where
// dagger.toml's targetVersion names its release. So is a private module, one that
// GOPRIVATE of update-policy.yaml's env names, and one that a rule of it leaves to
// something else by enabled: false: no public host is asked about either. The others are read
// where GOPROXY there says, and a note of the receipt says so when GOSUMDB there is off.
// +cache="session"
func (p *Pins) LookupRequirements(
	ctx context.Context, ws *dagger.Workspace,
) (*LookedUp, error) {
	source := treedirectory.Tree{Directory: lookupFiles.Source(ws)}

	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("pins lookup-requirements", version)

	now := time.Now()

	required, found, err := p.requirementsOf(ctx, source, now)
	if err == nil {
		err = noteUnverified(ctx, run, source)
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	lookedUp(run, found)
	outcome.Record(ctx, run)

	entries := make([]pinsreport.Requirement, len(required))
	for i := range required {
		entries[i] = pinsreport.Requirement{
			Found: found.Found[i], Module: required[i].Module, Replaced: required[i].Replaced,
		}
	}

	report, err := pinsreport.WriteRequirements(entries, found.Problems)
	if err != nil {
		return nil, err
	}

	return lookedUpAs(ctx, run, found, report, source, now)
}

// requirementsOf returns the direct requirements of source, and what Renovate finds of
// each at now.
func (p *Pins) requirementsOf(
	ctx context.Context, source tree.Tree, now time.Time,
) ([]requirements.Requirement, *lookups.LookedUp, error) {
	all, targeted, err := required(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	rules = rules.On(now)
	pins := requirementPins(all, targeted, rules)

	listed, err := p.listVersions(ctx, pins, rules, now)
	if err != nil {
		return nil, nil, err
	}

	withVersions(pins, listed, rules)

	found, err := p.askAbout(ctx, source, pins, now)

	return all, found, err
}

// errUnlisted is why a module is not known that Go was asked about and says nothing of.
var errUnlisted = errors.New("go list says nothing of it")

// required returns the direct requirements of source, and whether its dagger.toml names the
// release of Dagger's Go SDK, which that requirement then follows.
func required(
	ctx context.Context, source tree.Tree,
) (all []requirements.Requirement, targeted bool, err error) {
	if all, err = requirements.Read(ctx, source); err != nil {
		return nil, false, err
	}

	config, err := source.Contents(ctx, declaration.Config)
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	_, err = daggertoml.TargetVersion(config)
	if errors.Is(err, daggertoml.ErrNoTargetVersion) {
		return all, false, nil
	}

	return all, err == nil, err
}

// listVersions returns what Go lists of the module of each of pins that is looked up, asking
// where rules says. now
// has a later run list them anew: Dagger keeps what a command printed.
func (p *Pins) listVersions(
	ctx context.Context, pins []pinsrenovate.Pin, rules *policy.Policy, now time.Time,
) (map[string]*requirements.Versions, error) {
	modules := map[string]bool{}

	for i := range pins {
		if pins[i].Follows == "" && pins[i].Elsewhere == "" {
			modules[pins[i].Module] = true
		}
	}

	if len(modules) == 0 {
		return map[string]*requirements.Versions{}, nil
	}

	empty := core.NewDirectory().WithNewFile("go.mod", "module lookup\n")

	listed, err := p.toolchain(empty, rules).Ctr().
		WithEnvVariable("LISTED_AT", now.UTC().Format(time.RFC3339Nano)).
		WithExec(append([]string{goCommand, "list", "-m", "-e", "-versions", "-json"},
			slices.Sorted(maps.Keys(modules))...)).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the versions of the modules required: %w", err)
	}

	return requirements.ReadVersions(listed)
}

// withVersions gives each of pins that is looked up what listed says of its module, and
// which of its versions rules allow.
func withVersions(
	pins []pinsrenovate.Pin, listed map[string]*requirements.Versions, rules *policy.Policy,
) {
	for i := range pins {
		if pins[i].Follows != "" || pins[i].Elsewhere != "" {
			continue
		}

		switch of := listed[pins[i].Module]; {
		case of == nil:
			pins[i].Untold = errUnlisted
		case of.Err != nil:
			pins[i].Untold = of.Err
		default:
			pins[i].Newer = of.NewerThan(pins[i].Version)
			pins[i].Within = updates.Within(rules, &pins[i].Pin, pins[i].Newer)
		}
	}
}

// requirementPins returns required as Renovate is asked about them. targeted says that
// dagger.toml names the release of Dagger's Go SDK, and rules which modules something else moves.
func requirementPins(
	required []requirements.Requirement, targeted bool, rules *policy.Policy,
) []pinsrenovate.Pin {
	pins := make([]pinsrenovate.Pin, len(required))

	for i := range required {
		pins[i] = pinsrenovate.Pin{Pin: required[i].Pin, Module: required[i].Module}

		switch {
		case required[i].Replaced:
			pins[i].Follows = required[i].File
		case targeted && required[i].Module == daggerSDK:
			pins[i].Follows = declaration.Config
		default:
			pins[i].Elsewhere = updates.Skips(rules, &required[i].Pin)
		}
	}

	return pins
}
