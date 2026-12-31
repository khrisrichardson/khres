// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"

	"dagger/pins/floors"
	"dagger/pins/internal/dagger"
)

// oldAdvisoriesRule is the rule of the check: advisories written too long ago.
const oldAdvisoriesRule = "advisories-too-old"

// oldestAdvisories is how many days ago the advisories may have been written. A weekly
// upgrade writes them, so older ones mean that two in a row did not land.
const oldestAdvisories = 14

// wholeDay is how long a day of UTC lasts.
const wholeDay = 24 * time.Hour

// advisoriesAgeFiles is what AdvisoriesAge reads.
var advisoriesAgeFiles = declaration.Files{Inputs: []string{floors.File}}

// AdvisoriesAge fails when advisories.json was written more than 14 days ago.
//
// HeldFixes, and the checks of vuln-validate that judge what is pinned, go by that file and
// not by the day, so a commit has one verdict on any day. A vulnerability published since is
// in none of them. This is the one that goes by the day: write the file again with
// Advisories, as a weekly upgrade does.
//
// It passes on one day and fails on another with no change to the workspace, so it is for a
// scheduled run, on the file as it is committed. A run that writes the file first finds it
// new. It reads only the file, so a change that leaves the file alone doesn't affect it.
//
// Without the file, or with one that doesn't say when it was written or names a day still
// to come, it could not run. Its receipt examines the file.
// +check
// +cache="session"
func (*Pins) AdvisoriesAge(ctx context.Context, ws *dagger.Workspace) error {
	source, err := directory.Resolved(ctx, ws, advisoriesAgeFiles)
	if err != nil {
		return fmt.Errorf("find the advisories: %w", err)
	}

	return advisoriesAge(ctx, treedirectory.Tree{Directory: source}, time.Now())
}

// advisoriesAge is AdvisoriesAge of source at now.
func advisoriesAge(ctx context.Context, source tree.Tree, now time.Time) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("pins advisories-age", version)

	if err == nil {
		err = judgeAge(ctx, run, source, now)
	}

	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// judgeAge fills run with whether the advisories of source are too old at now.
func judgeAge(ctx context.Context, run *sarif.Run, source tree.Tree, now time.Time) error {
	written, err := writtenOn(ctx, source)
	if err != nil {
		return err
	}

	found, err := tooOld(written, now)
	if err != nil {
		return err
	}

	outcome.Reported(run, outcome.KindFile, floors.File)
	judge(run, found)

	return nil
}

// tooOld returns what is wrong at now with advisories written on the day written, if they are
// too old. A day still to come is an error.
func tooOld(written, now time.Time) ([]finding, error) {
	// Both are the start of a day in UTC, so their difference is whole days.
	days := int(now.Truncate(wholeDay).Sub(written) / wholeDay)

	switch {
	case days < 0:
		return nil, fmt.Errorf("%s says it was written on %s, a day still to come",
			floors.File, written.Format(time.DateOnly))
	case days <= oldestAdvisories:
		return nil, nil
	}

	return []finding{{uri: floors.File, rule: oldAdvisoriesRule, message: fmt.Sprintf(
		"%s was written on %s, %d days ago, and what was published since is in no check that "+
			"judges by it: write it again with the advisories generator, at most %d days apart",
		floors.File, written.Format(time.DateOnly), days, oldestAdvisories)}}, nil
}

// writtenOn returns the day that the advisories of source say they were written.
func writtenOn(ctx context.Context, source tree.Tree) (time.Time, error) {
	exists, err := source.Exists(ctx, floors.File)
	if err != nil {
		return time.Time{}, fmt.Errorf("find %s: %w", floors.File, err)
	}

	if !exists {
		return time.Time{}, errors.New("there is no " + floors.File +
			": write it with the advisories generator")
	}

	contents, err := source.Contents(ctx, floors.File)
	if err != nil {
		return time.Time{}, fmt.Errorf("read %s: %w", floors.File, err)
	}

	day, err := advisories.AskedOn([]byte(contents))
	if err != nil {
		return time.Time{}, err
	}

	if day == "" {
		return time.Time{}, errors.New(asked(day) + ": write it again with the advisories generator")
	}

	written, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return time.Time{}, fmt.Errorf("the day of %s: %w", floors.File, err)
	}

	return written, nil
}
