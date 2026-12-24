// Package main is a Dagger module that formats the workspace's Markdown with
// Prettier.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter"

	"dagger.io/dagger/core"

	"dagger/prettier-transform/internal/dagger"
	"dagger/prettier-transform/internal/dagger/clients/prettier"
)

// PrettierTransform formats the workspace's Markdown with Prettier.
type PrettierTransform struct{}

// markdowns matches the Markdown files.
const markdowns = "**/*.md"

// formatFiles is what Format reads and lays out: the Markdown files. It also
// reads .gitattributes, which says which are generated, and the files Prettier
// takes a file's options from, and the files to leave alone.
var formatFiles = declaration.Files{
	Inputs: []string{
		declaration.AttributesFiles, markdowns,
		"**/.prettierrc*", "**/prettier.config.*", "**/package.json", "**/.editorconfig",
		"**/.prettierignore", "**/.gitignore",
	},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{markdowns}, Part: declaration.Layout(),
	}},
}

// Format formats every hand-written Markdown file with Prettier.
//
// Its stale check fails when a file is not formatted. It fails when Prettier
// ignores an option of its configuration, so no file is formatted with options
// nobody chose, and when the workspace holds no hand-written Markdown file.
// +generate
func (*PrettierTransform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	source := formatFiles.Source(ws)

	files, err := formatter.Generator("format").
		Authored(ctx, source, "hand-written Markdown file", markdowns)
	if err != nil {
		return nil, err
	}

	formatted := prettier.New(prettier.PrettierOpts{Source: source}).Ctr().
		WithExec(append([]string{"--write"}, files...), dagger.ContainerWithExecOpts{
			UseEntrypoint: true,
		})

	log, err := formatted.Stderr(ctx)
	if err != nil {
		return nil, err
	}

	if err := ignored(log); err != nil {
		return nil, err
	}

	if err := warns(ctx); err != nil {
		return nil, err
	}

	return formatted.Directory(".").Changes(source), nil
}

// warns fails unless ignored knows Prettier's warning of an option it does not
// know. A release may word it differently, and every such option would then pass
// without a word. So Prettier formats a file with one, on its own, where no
// configuration of the workspace leaves it out.
func warns(ctx context.Context) error {
	const file = "file.md"

	log, err := prettier.New(prettier.PrettierOpts{
		Source: core.NewDirectory().
			WithNewFile(".prettierrc", "noSuchOption: true\n").
			WithNewFile(file, "# A title\n"),
	}).Ctr().
		WithExec([]string{"--write", file}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Stderr(ctx)
	if err != nil {
		return fmt.Errorf("format with an option Prettier does not know: %w", err)
	}

	if ignored(log) == nil {
		return fmt.Errorf("the warning Prettier gives of an option it does not know is "+
			"not in words this module knows: mend ignoredOption; it printed %q", log)
	}

	return nil
}

// ignoredOption is Prettier's warning of an option it does not know, which it
// prints for every file it formats.
var ignoredOption = regexp.MustCompile(`(?m)\[warn\] (Ignored unknown option .+)$`)

// ignored returns an error for each option that log, what Prettier printed on
// its standard error, says it ignored, such as a misspelled one. Prettier itself
// formats with the option's default and exits 0.
func ignored(log string) error {
	var options []string

	for _, m := range ignoredOption.FindAllStringSubmatch(log, -1) {
		if !slices.Contains(options, m[1]) {
			options = append(options, m[1])
		}
	}

	errs := make([]error, len(options))
	for i, option := range options {
		errs[i] = fmt.Errorf("the configuration of Prettier: %s", option)
	}

	return errors.Join(errs...)
}
