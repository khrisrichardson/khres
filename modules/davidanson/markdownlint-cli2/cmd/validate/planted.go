// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/markdownlint-cli2-validate/internal/dagger/clients/markdownlint"
)

// The checks that Planted controls, by DAG link.
const (
	lintCheck       = "dag://#MarkdownlintCli2Validate.lint"
	shellWidthCheck = "dag://#MarkdownlintCli2ValidateDocument.shellWidth"
)

const (
	plantedDocument = "planted.md"
	// wide and narrow hold a shell line past and within Prettier's width of 80. wide
	// has a space past it, where the line can break.
	wide = "```sh\necho a line that runs past the width that Prettier formats Markdown with, " +
		"and has a space there\n```\n"
	narrow = "```sh\necho planted\n```\n"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of markdownlint-cli2 that writes its report another way could have a
// check find nothing, which reads as Markdown with no problem.
// So this runs each check, on the pinned markdownlint-cli2, over workspaces of planted files:
// one it must report, one it must pass, and one that must end could not run. It does
// not read the workspace, so it says nothing of what the
// workspace's own configuration turns off.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *MarkdownlintCli2Validate) Planted(ctx context.Context) error {
	version, err := markdownlint.New().Pinned(ctx)

	return control.Check(ctx, "markdownlint-cli2-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *MarkdownlintCli2Validate) controls() []control.Control {
	const (
		heading       = "# Planted\n"
		configuration = ".markdownlint-cli2.yaml"
		prettierrc    = ".prettierrc.json"
	)

	document := core.NewDirectory().WithNewFile(plantedDocument, heading)

	return []control.Control{
		{
			Check: lintCheck, Input: "a heading a level too deep",
			Want: outcome.Findings, At: plantedDocument, Says: "MD001",
			Run: v.onLint(document.WithNewFile(plantedDocument, heading+"\n### Deep\n")),
		},
		{
			Check: lintCheck, Input: "a heading", Want: outcome.Clean, At: plantedDocument,
			Run: v.onLint(document),
		},
		{
			Check: lintCheck, Input: "a configuration that does not parse",
			Want: outcome.CouldNotRun, Says: configuration,
			Run: v.onLint(document.WithNewFile(configuration, "config: [\n")),
		},
		{
			Check: shellWidthCheck, Input: "a wide shell line",
			Want: outcome.Findings, At: plantedDocument, Says: "shell-width",
			Run: v.onShellWidth(document.WithNewFile(plantedDocument, wide)),
		},
		{
			Check: shellWidthCheck, Input: "a narrow shell line",
			Want: outcome.Clean, At: plantedDocument,
			Run: v.onShellWidth(document.WithNewFile(plantedDocument, narrow)),
		},
		{
			Check: shellWidthCheck, Input: "a configuration of Prettier that does not parse",
			Want: outcome.CouldNotRun, Says: prettierrc,
			Run: v.onShellWidth(document.WithNewFile(plantedDocument, narrow).
				WithNewFile(prettierrc, "{")),
		},
	}
}

// onLint returns a run of Lint on the workspace dir is.
func (v *MarkdownlintCli2Validate) onLint(dir *core.Directory) func(context.Context) error {
	return func(ctx context.Context) error { return v.Lint(ctx, dir.AsWorkspace()) }
}

// onShellWidth returns a run of ShellWidth on the planted document of the workspace
// dir is.
func (v *MarkdownlintCli2Validate) onShellWidth(
	dir *core.Directory,
) func(context.Context) error {
	return func(ctx context.Context) error {
		documents, err := v.Documents(ctx, dir.AsWorkspace())
		if err != nil {
			return err
		}

		document, err := documents.Document(ctx, plantedDocument)
		if err != nil {
			return err
		}

		return document.ShellWidth(ctx)
	}
}
