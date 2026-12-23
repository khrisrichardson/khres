// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"

	"dagger/markdownlint-cli2-validate/internal/dagger/clients/markdownlint"
)

const (
	// problemsFound is the status markdownlint-cli2 exits with when it found an
	// error, as https://github.com/DavidAnson/markdownlint-cli2#exit-codes
	// documents: any other but 0 is a run that failed.
	problemsFound = 1
	// warning is the level of a problem of a rule the configuration makes a
	// warning, which markdownlint-cli2 reports without failing.
	warning = "warning"
	// launcherPath is where launcher is mounted.
	launcherPath = "/lint.mjs"
)

// launcher runs markdownlint-cli2 and prints what it finds as a SARIF log.
//
//go:embed lint.mjs
var launcher string

// examine runs markdownlint-cli2 on the hand-written Markdown of source, which
// is lint's, and fills run with those files, which it examined, and each
// problem it found, and returns why it could not run, if it could not.
func examine(
	ctx context.Context, lint *markdownlint.Markdownlint, run *sarif.Run,
	source *core.Directory,
) error {
	files, err := attributesdirectory.Authored(ctx, source, "**/*.md")
	if err != nil {
		return err
	}

	if len(files) == 0 {
		// Markdown is what it judges, and a workspace with none gives it
		// nothing to examine, which is no pass: given no path,
		// markdownlint-cli2 would check whatever its configuration names.
		return errors.New("there is no hand-written Markdown to examine")
	}

	ctr := lint.Ctr()

	entrypoint, err := ctr.Entrypoint(ctx)
	if err != nil {
		return err
	}

	args := append([]string{"node", launcherPath}, entrypoint...)
	for _, f := range files {
		// markdownlint-cli2 reads arguments as globs; a leading : makes one a
		// literal path.
		args = append(args, ":"+f)
	}

	// Any status but 0 is an error here, since Dagger caches a run it accepts.
	report, err := ctr.WithNewFile(launcherPath, launcher).WithExec(args).Stdout(ctx)

	var (
		code   int
		stderr string
	)

	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		code, report, stderr = exited.ExitCode, exited.Stdout, exited.Stderr
	} else if err != nil {
		return err
	}

	return judge(run, code, report, stderr, files)
}

// judge fills run from one markdownlint-cli2 run, which exited with code,
// printed report, a SARIF log, and stderr, over files, and returns why it could
// not run, if it could not. markdownlint-cli2 exits problemsFound when it
// reports an error, so 0 with none is clean, problemsFound with some is
// findings, and anything else could not run: any other status, a status that
// disagrees with the report, and a report that does not read. A warning alone
// is not a finding, as it is not to markdownlint-cli2.
func judge(run *sarif.Run, code int, report, stderr string, files []string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	for _, f := range files {
		run.AddDistinctArtifact(f)
	}

	if code != 0 && code != problemsFound {
		return fmt.Errorf("markdownlint-cli2 exited %d: %s", code, strings.TrimSpace(stderr))
	}

	// Strict, it leaves a run's results null when the log has none, which says
	// they are unknown, and not an empty list, which would say there are none.
	log, err := sarif.FromString(report, sarif.WithStrictValidation())
	if err != nil {
		return fmt.Errorf("read markdownlint-cli2's SARIF: %w: %s", err, strings.TrimSpace(stderr))
	}

	if len(log.Runs) != 1 || log.Runs[0] == nil || log.Runs[0].Results == nil {
		return errors.New("markdownlint-cli2's SARIF is not one run with its results")
	}

	found := slices.DeleteFunc(log.Runs[0].Results, func(r *sarif.Result) bool {
		return r.Level == warning
	})

	switch {
	case code == problemsFound && len(found) == 0:
		return fmt.Errorf("markdownlint-cli2 exited %d with no error", code)
	case code == 0 && len(found) > 0:
		return fmt.Errorf("markdownlint-cli2 exited 0 with %d errors", len(found))
	}

	run.Results = make([]*sarif.Result, len(found))
	for i, r := range found {
		run.Results[i] = restated(r)
	}

	invocation.WithExecutionSuccessful(true)

	return nil
}

// restated returns r, a result read from markdownlint-cli2's log, as a new one
// with its rule, level, message and places. go-sarif reads a number a log
// leaves out as 0, such as a region's offset or a rule's index, which would
// state what markdownlint-cli2 did not; its constructors leave it out.
func restated(r *sarif.Result) *sarif.Result {
	out := sarif.NewResult().WithLevel(r.Level).WithMessage(r.Message)
	out.RuleID = r.RuleID

	for _, l := range r.Locations {
		if l == nil || l.PhysicalLocation == nil || l.PhysicalLocation.ArtifactLocation == nil {
			continue
		}

		place := sarif.NewPhysicalLocation()
		place.ArtifactLocation = sarif.NewArtifactLocation()
		place.ArtifactLocation.URI = l.PhysicalLocation.ArtifactLocation.URI

		if from := l.PhysicalLocation.Region; from != nil {
			place.Region = sarif.NewRegion()
			place.Region.StartLine, place.Region.EndLine = from.StartLine, from.EndLine
			place.Region.StartColumn, place.Region.EndColumn = from.StartColumn, from.EndColumn
		}

		out.Locations = append(out.Locations, sarif.NewLocationWithPhysicalLocation(place))
	}

	return out
}
