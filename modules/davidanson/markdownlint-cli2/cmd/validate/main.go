// Package main is a Dagger module that checks the workspace's Markdown,
// relative links included, with markdownlint-cli2, and the width of its shell
// blocks.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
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
// fenced code without a language.
// +check
func (*MarkdownlintCli2Validate) Lint(ctx context.Context, ws *dagger.Workspace) error {
	src := lintFiles.Source(ws)

	files, err := attributesdirectory.Authored(ctx, src, "**/*.md")
	if err != nil {
		return err
	}

	args := make([]string, 0, len(files))
	for _, f := range files {
		// markdownlint-cli2 reads arguments as globs; a leading : makes one a
		// literal path.
		args = append(args, ":"+f)
	}

	lint := markdownlint.New(markdownlint.MarkdownlintOpts{Source: src, Args: args})

	if len(args) == 0 {
		// Markdown is what it judges, and a workspace with none gives it
		// nothing to examine, which is no pass.
		version, err := lint.Pinned(ctx)
		if err != nil {
			return err
		}

		return outcome.Nothing(ctx, "markdownlint-cli2", version)
	}

	return lint.Check(ctx)
}
