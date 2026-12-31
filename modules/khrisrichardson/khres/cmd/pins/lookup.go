// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/pins/internal/dagger"
	"dagger/pins/lookups"
)

// lookupFiles is what the lookups read: every file a pin may be in, and the update policy.
var lookupFiles = declaration.Files{Inputs: declaration.AllFiles, Network: true}

// LookedUp is what Lookup found of the workspace's pins.
type LookedUp struct {
	// Outcome is how the run ended: clean, when every pin was looked up, whether or
	// not it is current; or could not run, when one was not.
	Outcome string
	// Reason names each pin that was not looked up, and why. It is empty when
	// Outcome is clean.
	Reason string
	// Receipt is the run in SARIF 2.1.0: the files whose pins it looked up.
	Receipt string
	// Passed names each rule of update-policy.yaml whose day has passed. It no longer holds
	// a pin here, and is there to remove: a fix for a vulnerability that it leaves out still
	// waits for that. It is no fault, so it leaves Outcome as it is.
	Passed string
	// Skipped names each pin that no registry was asked about, since a rule of
	// update-policy.yaml says that something else moves it, or GOPRIVATE there that it is
	// private, and which. It is no fault, so it leaves Outcome as it is.
	Skipped string
	// InternalHosts names each host at an internal address, as one of a private network,
	// that the lookup asked and no marker names, and the registry that led to it, as by a
	// redirect or for a token. It is no fault, so it leaves Outcome as it is, but a public
	// registry has no reason to lead to one.
	InternalHosts string
	// IgnoredSettings names each kind of setting of the .npmrc given that would say where a
	// package is from, or log in to a registry by anything but a token, and is not read, and
	// where to state it instead. It names no value, registry or scope. It is no fault, so it
	// leaves Outcome as it is.
	IgnoredSettings string
	// UnusedCertificates names each folder of the registry certificates given whose host is
	// no registry of a pin that was looked up, nor issues the tokens of one. It may be
	// misspelled, or a host that only apply is led to. It is no fault, so it leaves Outcome
	// as it is.
	UnusedCertificates string
	// Report is Renovate's report.json, whatever the outcome.
	Report *dagger.File
}

// Lookup reports, for every marked pin of the workspace, whether it is current, and
// changes nothing.
//
// The report is Renovate's report.json, with each package named by its purl, as Apply reads
// it. A pin that is current has no update. One that moves has the version it moves to. One
// that is held has the version held back, with pendingChecks set and the reason in
// prBodyNotes. One written from a file of the workspace, as the engine's image is from
// dagger.toml, is skipped, and so is one that a rule of update-policy.yaml leaves to
// something else, by enabled: false, or a Go module that GOPRIVATE there names: no registry
// is asked about it, and Skipped says why. A pin whose source could not be read has a warning
// that says why, and never reads as current. The others are still reported, and Outcome says
// that the run could not look up every pin.
//
// Renovate asks each registry in a run of its own, all at once, and holds each pin to
// what update-policy.yaml says of it. A registry that refuses, as one over its limit
// does, costs its own pins, which have a warning that says so, and no others. A version
// that the policy or the release-age floor holds back is named, with pendingChecks set. So
// is a new commit of a Git branch, or an archive from a host outside GitHub, since neither
// has a date to tell its age by: it waits until a rule of the policy says that it may move
// without one, by minimumReleaseAgeBehaviour: timestamp-optional.
//
// A release that fixes a known vulnerability of the one a pin is at, or would move to,
// does not wait for its age, as osv.dev knows npm packages, crates, Wolfi packages and Go
// modules. The policy still keeps a pin from it.
//
// Apply still has to say of an image how old it is, since few image registries do, and of
// any version whether its signature rule accepts it. A Transformer's own policy is not
// read here: state it in update-policy.yaml.
// +cache="session"
func (p *Pins) Lookup(ctx context.Context, ws *dagger.Workspace) (*LookedUp, error) {
	source := lookupFiles.Source(ws)

	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("pins lookup", version)

	workspace, now := treedirectory.Tree{Directory: source}, time.Now()

	found, err := p.askRenovate(ctx, workspace, now)
	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	lookedUp(run, found)
	outcome.Record(ctx, run)

	return lookedUpOf(ctx, run, found, workspace, now)
}

// lookedUp fills run with the files of found, or with why not every pin was looked
// up.
func lookedUp(run *sarif.Run, found *lookups.LookedUp) {
	files := make([]string, len(found.Found))
	for i := range found.Found {
		files[i] = found.Found[i].Pin.File
	}

	slices.Sort(files)

	outcome.Reported(run, outcome.KindFile, slices.Compact(files)...)
	judge(run, nil)

	if wrong := found.Unread(); len(wrong) > 0 {
		outcome.Failed(run, errors.New(strings.Join(wrong, "\n")))
	}
}

// lookedUpOf returns how run ended, beside the report of found and what lookedUpAs reads.
func lookedUpOf(
	ctx context.Context, run *sarif.Run, found *lookups.LookedUp, source tree.Tree, now time.Time,
) (*LookedUp, error) {
	report, err := pinsreport.Write(found.Found, found.Problems)
	if err != nil {
		return nil, err
	}

	return lookedUpAs(ctx, run, found, report, source, now)
}

// lookedUpAs returns how run ended, beside report, the pins of found that were skipped, and
// the rules of source's update policy that have passed at now.
func lookedUpAs(
	ctx context.Context, run *sarif.Run, found *lookups.LookedUp, report string,
	source tree.Tree, now time.Time,
) (*LookedUp, error) {
	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	receipt, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("write the receipt: %w", err)
	}

	l := &LookedUp{
		Outcome: outcome.Of(run).String(), Receipt: string(receipt),
		Passed:  strings.Join(rules.Passed(now), "\n"),
		Skipped: strings.Join(found.Skipped(), "\n"),
		Report:  core.NewFile("report.json", report),

		InternalHosts:   strings.Join(found.InternalHosts, "\n"),
		IgnoredSettings: strings.Join(found.Ignored, "\n"),

		UnusedCertificates: strings.Join(found.UnusedRoots, "\n"),
	}
	if err := outcome.Err(run); err != nil {
		l.Reason = err.Error()
	}

	return l, nil
}
