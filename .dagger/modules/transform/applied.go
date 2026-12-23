// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"

	"dagger/transform/internal/dagger"
)

// applyFiles is what Apply reads: every file that may hold a marked pin.
var applyFiles = declaration.Files{Inputs: khrespins.MarkedPatterns, Network: true}

// Applied is what Apply did with a lookup report. Its changes hold only the
// pins that moved, so read its outcome before using them: a pin that was
// refused, or that could not be judged, is not among them.
type Applied struct {
	// Outcome is how the run ended: clean, when the report has an entry for
	// every pin and each it has an update for moved; findings, when a pin was
	// refused; or could not run, when a pin could not be judged, as one the
	// report has no entry for cannot.
	Outcome string
	// Reason names each pin that did not move, and why. It is empty when
	// Outcome is clean.
	Reason string
	// Receipt is the run in SARIF 2.1.0: the files it examined and the pins it
	// refused.
	Receipt string
	// Changes are the pins that moved.
	Changes *dagger.Changeset
}

// Apply moves the workspace's pins to the versions a lookup report offers.
//
// The report is Renovate's report.json, with each package named by its purl. A
// pin is found by its marker, and its version and what fixes its content move
// together, where they stand. Before a pin is written, the version is looked up
// at its source: one that does not exist, whose tag names another commit than
// the report says, or that is not newer, is refused. Each pin is judged alone,
// so the others still move, and Outcome says whether every one did.
//
// It moves the pins of a Git tag and its commit. An update of another kind
// could not run, and says so. It fails, with nothing to use, when the report
// does not parse, has an entry no pin matches, or offers a pin several versions.
// +cache="session"
func (*Transform) Apply(
	ctx context.Context,
	ws *dagger.Workspace,
	// Renovate's report.json.
	report *dagger.File,
) (*Applied, error) {
	source := applyFiles.Source(ws)

	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("transform apply", version)

	result, err := applyReport(ctx, source, report)
	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	receive(run, result)
	outcome.Record(ctx, run)

	out := source
	for _, file := range slices.Sorted(maps.Keys(result.Written)) {
		out = out.WithNewFile(file, result.Written[file])
	}

	return appliedOf(run, out.Changes(source))
}

// applyReport returns what moving source's pins as report says does.
func applyReport(
	ctx context.Context, source *dagger.Directory, report *dagger.File,
) (*pinsapply.Result, error) {
	text, err := report.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the report: %w", err)
	}

	return pinsapply.Run(ctx, treedirectory.Tree{Directory: source}, text, gitTag)
}

// gitTag returns the commit tag names in the Git repository at url, and false
// when it has no such tag.
func gitTag(ctx context.Context, url, tag string) (commit string, ok bool, err error) {
	repo := core.Git(url)

	tags, err := repo.Tags(ctx, core.GitRepositoryTagsOpts{Patterns: []string{"refs/tags/" + tag}})
	if err != nil {
		return "", false, err
	}

	// The pattern is a glob, which another tag may match.
	if !slices.Contains(tags, tag) {
		return "", false, nil
	}

	commit, err = repo.Tag(tag).CommitSHA(ctx)

	return commit, err == nil, err
}

// receive fills run with what result examined and refused, or with why it could
// not judge every pin.
func receive(run *sarif.Run, result *pinsapply.Result) {
	found := make([]finding, len(result.Refused))
	for i, r := range result.Refused {
		found[i] = finding{uri: r.File, rule: r.Rule, message: r.Message}
	}

	outcome.Reported(run, outcome.KindFile, result.Examined...)
	judge(run, found)

	if err := result.Err(); err != nil {
		outcome.Failed(run, err)
	}
}

// appliedOf returns how run ended, beside the changes it made.
func appliedOf(run *sarif.Run, changes *dagger.Changeset) (*Applied, error) {
	receipt, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("write the receipt: %w", err)
	}

	a := &Applied{Outcome: outcome.Of(run).String(), Receipt: string(receipt), Changes: changes}
	if err := outcome.Err(run); err != nil {
		a.Reason = err.Error()
	}

	return a, nil
}
