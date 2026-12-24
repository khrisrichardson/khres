// Package main is a Dagger module that formats the workspace's Go with the
// formatters its golangci-lint configuration enables.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter"

	"dagger.io/dagger/core"

	"dagger/golangci-lint-transform/internal/dagger"
	golangcilint "dagger/golangci-lint-transform/internal/dagger/clients/golangci-lint"
)

// GolangciLintTransform formats the workspace's Go with golangci-lint.
type GolangciLintTransform struct{}

// formatFiles is what Format reads and lays out: the Go files. It also reads
// .gitattributes, which says which are generated, golangci-lint's
// configuration, and each go.mod and go.sum, by which goimports finds the
// package a file fails to import.
var formatFiles = declaration.Files{
	Inputs: []string{
		declaration.AttributesFiles, module.GoSources, module.GoMods, module.GoSums,
		".golangci.*",
	},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{module.GoSources}, Part: declaration.Layout(),
	}},
}

// Format runs golangci-lint's formatters on every hand-written Go file.
//
// It runs those the workspace's golangci-lint configuration enables, such as
// goimports. Its stale check fails when a file is not formatted. It fails
// naming each file a formatter cannot read, and when the workspace holds no
// hand-written Go file.
// +generate
func (*GolangciLintTransform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	source := formatFiles.Source(ws)

	files, err := formatter.Generator("format").
		Authored(ctx, source, "hand-written Go file", module.GoSources)
	if err != nil {
		return nil, err
	}

	// golangci-lint fmt walks no directory whose name starts with a dot, such as
	// .dagger, so it is given every file by name.
	command := golangcilint.New(golangcilint.GolangciLintOpts{Source: source}).
		Fmt().WithExec(files)

	log, err := command.Container().Stderr(ctx)
	if err != nil {
		return nil, err
	}

	if err := skipped(log); err != nil {
		return nil, err
	}

	if err := warns(ctx); err != nil {
		return nil, err
	}

	return command.Changes(), nil
}

// warns fails unless skipped knows golangci-lint's warning of a file it cannot
// format. A release may word it differently, and every such file would then pass
// without a word. So golangci-lint formats one that does not parse, on its own,
// where no configuration of the workspace leaves it out.
func warns(ctx context.Context) error {
	const file = "unparseable.go"

	log, err := golangcilint.New(golangcilint.GolangciLintOpts{
		Source: core.NewDirectory().
			WithNewFile(".golangci.yaml", "version: \"2\"\nformatters:\n  enable: [gofmt]\n").
			WithNewFile(file, "package unparseable\n\nfunc {\n"),
	}).Fmt().WithExec([]string{file}).Container().Stderr(ctx)
	if err != nil {
		return fmt.Errorf("format a file that does not parse: %w", err)
	}

	if skipped(log) == nil {
		return fmt.Errorf("golangci-lint no longer warns of a file it cannot format in words "+
			"this module knows: mend skipWarning; it printed %q", log)
	}

	return nil
}

// skipWarning is golangci-lint's warning of a file a formatter could not
// format, a quoted message that names the formatter, the file and why.
var skipWarning = regexp.MustCompile(`(?m) msg=("\([^)]+\) formatting file .+")$`)

// skipped returns an error for each file that log, what golangci-lint fmt
// printed on its standard error, says a formatter could not format, such as one
// that does not parse. golangci-lint itself leaves such a file as it is and
// exits 0.
func skipped(log string) error {
	var said []string

	for _, m := range skipWarning.FindAllStringSubmatch(log, -1) {
		message, err := strconv.Unquote(m[1])
		if err != nil {
			message = m[1]
		}

		if !slices.Contains(said, message) {
			said = append(said, message)
		}
	}

	errs := make([]error, len(said))
	for i, message := range said {
		errs[i] = fmt.Errorf("golangci-lint skipped a file: %s", message)
	}

	return errors.Join(errs...)
}
