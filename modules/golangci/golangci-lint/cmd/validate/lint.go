// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"

	"dagger/golangci-lint-validate/internal/dagger"
	gotool "dagger/golangci-lint-validate/internal/dagger/clients/golang"
	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

// The statuses golangci-lint exits with, as its pkg/exitcodes names them: any
// other is a run that failed.
const (
	// issuesFound is the status of a run that reported an issue.
	issuesFound = 1
	// noGoFiles is the status of a run that found no Go file to analyze.
	noGoFiles = 5
)

// sarifReport is where golangci-lint writes its report, outside the source,
// so that nothing else it prints mixes into it.
const sarifReport = "/tmp/golangci-lint.sarif"

// examine runs golangci-lint in the module and fills run with what it examined,
// the module's packages, and what it found, golangci-lint's own SARIF
// results, and returns why it could not run, if it could not.
func (m *GoModule) examine(
	ctx context.Context, lint *golangcilint.GolangciLint, run *sarif.Run,
) error {
	listed, err := gotool.New(gotool.GolangOpts{Source: m.Source}).WithWorkDir(m.Path).
		List().Stdout(ctx)
	if err != nil {
		return fmt.Errorf("list the module's packages: %w", err)
	}

	packages, err := golist.OwnPackages(listed)
	if err != nil {
		return err
	}

	ran := lint.Run().WithExec([]string{"--output.sarif.path=" + sarifReport}).
		Container(golangcilint.GolangciLintCommandContainerOpts{Expect: dagger.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return err
	}

	var report, stderr string
	if code == 0 || code == issuesFound {
		report, err = ran.File(sarifReport).Contents(ctx)
	} else {
		stderr, err = ran.Stderr(ctx)
	}

	if err != nil {
		return err
	}

	paths := make([]string, len(packages))
	for i, p := range packages {
		paths[i] = p.ImportPath
	}

	return judge(run, code, report, stderr, paths)
}

// judge fills run from one golangci-lint run, which exited with code, wrote
// report, its SARIF, and printed stderr, over packages, and returns why it
// could not run, if it could not. golangci-lint exits issuesFound when it
// reports an issue, so 0 with nothing found is clean, issuesFound with
// something found is findings, and anything else could not run: noGoFiles,
// which examined nothing, any other status, issuesFound with nothing found, 0
// with something found, and a report that does not read as one SARIF run.
func judge(run *sarif.Run, code int, report, stderr string, packages []string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	for _, p := range packages {
		run.AddDistinctArtifact(p)
	}

	switch code {
	case 0, issuesFound:
	case noGoFiles:
		return errors.New("golangci-lint found no Go file to analyze")
	default:
		return fmt.Errorf("golangci-lint exited %d: %s", code, stderr)
	}

	read, err := sarif.FromString(report)
	if err != nil {
		return fmt.Errorf("read golangci-lint's SARIF: %w", err)
	}

	if len(read.Runs) != 1 {
		return fmt.Errorf("golangci-lint's SARIF holds %d runs, not one", len(read.Runs))
	}

	results := read.Runs[0].Results
	if results == nil {
		results = []*sarif.Result{}
	}

	switch {
	case code == issuesFound && len(results) == 0:
		return fmt.Errorf("golangci-lint exited %d with no result", code)
	case code == 0 && len(results) > 0:
		return fmt.Errorf("golangci-lint exited 0 with %d results", len(results))
	}

	run.Results = results

	invocation.WithExecutionSuccessful(true)

	return nil
}
