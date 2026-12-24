// Package main is a Dagger module that formats the workspace's shell, in scripts
// and in Markdown, with shfmt.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/shfmt-transform/internal/dagger"
	"dagger/shfmt-transform/internal/dagger/clients/shfmt"
)

// ShfmtTransform formats the workspace's shell with shfmt.
type ShfmtTransform struct{}

// flagWrite makes shfmt rewrite the files it is given in place.
const flagWrite = "-w"

// formatFiles is what Format reads and lays out: any file, since shfmt finds a
// script by its first line as well as by its name.
var formatFiles = declaration.Files{
	Inputs: declaration.AllFiles,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: declaration.AllFiles, Part: declaration.Layout(),
	}},
}

// Format formats every hand-written shell script with shfmt.
//
// It formats the scripts shfmt finds, by a shell's extension or a shebang that
// names one. Its stale check fails when a script is not formatted. It fails
// when the workspace holds no hand-written script.
// +generate
func (*ShfmtTransform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	source := formatFiles.Source(ws)

	authored, err := attributesdirectory.WithoutGenerated(ctx, source)
	if err != nil {
		return nil, err
	}

	out, err := shfmt.New(shfmt.ShfmtOpts{Source: authored, Args: script.Find()}).Run(ctx)
	if err != nil {
		return nil, fmt.Errorf("find shell scripts: %w", err)
	}

	files := script.Listed(out)
	if len(files) == 0 {
		return nil, formatter.Generator("format").FoundNo(ctx, "hand-written shell script")
	}

	return written(source, files), nil
}

// written returns what shfmt changes of files, each a script of source.
func written(source *dagger.Directory, files []string) *dagger.Changeset {
	return shfmt.New(shfmt.ShfmtOpts{
		Source: source, Args: append([]string{flagWrite}, files...),
	}).Changes()
}
