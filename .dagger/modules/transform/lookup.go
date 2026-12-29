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

	"dagger/transform/internal/dagger"
	"dagger/transform/internal/dagger/clients/pins"
	"dagger/transform/moves"
)

// lookupFiles is what Lookup reads: what Pins does.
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
	// Report is Renovate's report.json, whatever the outcome.
	Report *dagger.File
}

// Lookup reports, for every marked pin of the workspace, whether it is current, and
// changes nothing.
//
// It looks the pins up as Pins does and holds the versions Pins holds, so it says
// what Pins would do. The report is Renovate's report.json, with each package
// named by its purl, as Apply reads it. A pin that is current has no update. One
// that moves has the version it moves to. One that is held has the version held
// back, with pendingChecks set and the reason in prBodyNotes. One written from a
// file of the workspace, as the engine's image is from dagger.toml, is skipped.
//
// A pin whose source could not be read has a warning that says why, and never
// reads as current. The others are still reported, and Outcome says that the run
// could not look up every pin. A version has a releaseTimestamp only where it is
// held for its age, since the lookups report no other's.
// +cache="session"
func (t *Transform) Lookup(ctx context.Context, ws *dagger.Workspace) (*LookedUp, error) {
	source := lookupFiles.Source(ws)

	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("transform lookup", version)

	workspace := treedirectory.Tree{Directory: source}

	found, err := moves.Lookup(ctx, t.host(), workspace)
	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	lookedUp(run, found)
	outcome.Record(ctx, run)

	return lookedUpOf(ctx, run, found, workspace, time.Now())
}

// lookedUp fills run with the files of found, or with why not every pin was looked
// up.
func lookedUp(run *sarif.Run, found *moves.LookedUp) {
	files := make([]string, len(found.Found))
	for i := range found.Found {
		files[i] = found.Found[i].Pin.File
	}

	slices.Sort(files)

	outcome.Reported(run, outcome.KindFile, slices.Compact(files)...)
	run.Results = []*sarif.Result{}
	run.Invocations[0].WithExecutionSuccessful(true)

	if wrong := found.Unread(); len(wrong) > 0 {
		outcome.Failed(run, errors.New(strings.Join(wrong, "\n")))
	}
}

// lookedUpOf returns how run ended, beside the report of found and what lookedUpAs reads.
func lookedUpOf(
	ctx context.Context, run *sarif.Run, found *moves.LookedUp, source tree.Tree, now time.Time,
) (*LookedUp, error) {
	report, err := pinsreport.Write(found.Found, found.Problems)
	if err != nil {
		return nil, err
	}

	return lookedUpAs(ctx, run, report, source, now)
}

// lookedUpAs returns how run ended, beside report and the rules of source's update policy
// that have passed at now.
func lookedUpAs(
	ctx context.Context, run *sarif.Run, report string, source tree.Tree, now time.Time,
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
		Passed: strings.Join(rules.Passed(now), "\n"),
		Report: core.NewFile("report.json", report),
	}
	if err := outcome.Err(run); err != nil {
		l.Reason = err.Error()
	}

	return l, nil
}

// CompareLookups returns, in Markdown, each marked pin of the workspace that the pins
// module's apply would treat differently by what Lookup finds than by what that module's own
// lookup does, with what each comes to and why, and changes nothing.
// +cache="session"
func (t *Transform) CompareLookups(ctx context.Context, ws *dagger.Workspace) (string, error) {
	found, err := t.Lookup(ctx, ws)
	if err != nil {
		return "", err
	}

	return t.pinsModule().CompareLookups(ctx, ws, found.Report,
		pins.PinsCompareLookupsOpts{From: "The transformers"})
}
