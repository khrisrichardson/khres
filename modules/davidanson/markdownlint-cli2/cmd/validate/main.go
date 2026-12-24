// Package main is a Dagger module that checks the workspace's Markdown,
// relative links included, with markdownlint-cli2, and the width of its shell
// blocks.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/markdownlint-cli2-validate/internal/dagger"
	"dagger/markdownlint-cli2-validate/internal/dagger/clients/markdownlint"
)

// MarkdownlintCli2Validate checks the workspace's Markdown with markdownlint,
// and the width of its shell blocks.
type MarkdownlintCli2Validate struct{}

// lintFiles is what Lint reads: every file, since a relative link may name any,
// besides the Markdown, markdownlint's configuration and .gitattributes.
var lintFiles = declaration.Files{Inputs: declaration.AllFiles}

// Lint fails when markdownlint reports a problem in the Markdown, or there is none.
//
// Its rules are in .markdownlint-cli2.yaml, which turns off the rules Prettier
// already decides, so the two never disagree: Prettier owns the layout, and
// markdownlint the structure, such as heading levels, link fragments and
// fenced code without a language. Its receipt examines each Markdown file and
// finds each problem at its file and line, and its column where the rule gives
// one, under its rule, read from the SARIF of markdownlint-cli2's own formatter.
// It leaves out the warnings, which do not fail it.
// +check
func (*MarkdownlintCli2Validate) Lint(ctx context.Context, ws *dagger.Workspace) error {
	run := lintRun(ctx, ws, lintFiles, "")
	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// LintReport returns the SARIF 2.1.0 log of the run Lint judges, however it
// ended: clean, with findings, or could not run, which only its invocation's
// executionSuccessful tells apart. A check that passes returns nothing, so this
// is where a caller reads what a clean one examined: each Markdown file, given,
// since markdownlint-cli2 does not say what it read.
func (*MarkdownlintCli2Validate) LintReport(
	ctx context.Context,
	ws *dagger.Workspace,
	// A value made for this one run. markdownlint-cli2 runs again for a new one, and the
	// report repeats it, as the nonce of its run's properties, so a report
	// that does is not an earlier run's.
	// +optional
	nonce string,
) (*core.File, error) {
	run := lintRun(ctx, ws, lintFiles, nonce)
	outcome.Repeat(run, nonce)

	log, err := outcome.Log(run)
	if err != nil {
		return nil, err
	}

	return core.NewFile("lint.sarif", log), nil
}

// lintRun returns the receipt of a run of markdownlint-cli2 on the workspace,
// which reads what files declares, however it ended, given nonce when the caller
// made one.
func lintRun(
	ctx context.Context, ws *dagger.Workspace, files declaration.Files, nonce string,
) *sarif.Run {
	src := files.Source(ws)
	lint := markdownlint.New(markdownlint.MarkdownlintOpts{Source: src})

	version, err := lint.Pinned(ctx)
	run := outcome.NewRun("markdownlint-cli2", version)

	if err == nil {
		err = examine(ctx, lint, run, src, nonce)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	return run
}
