// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown"
	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown/fenced"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/shellcheck-validate/internal/dagger"
	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
)

// documentsFiles is what the check of each Markdown file reads: the file, and
// ShellCheck's configuration.
var documentsFiles = declaration.Files{
	Collection: markdown.Files,
	Inputs:     []string{"**/.shellcheckrc"},
}

// Documents returns the workspace's hand-written Markdown, each file checked
// by a check of its own that holds only the file and ShellCheck's configuration.
func (*ShellcheckValidate) Documents(
	ctx context.Context, ws *dagger.Workspace,
) (*Documents, error) {
	paths, root, err := collection.Root(ctx, ws, documentsFiles)
	if err != nil {
		return nil, err
	}

	return &Documents{Paths: paths, Root: root}, nil
}

// Documents are the workspace's hand-written Markdown files, keyed by path.
// +collection
type Documents struct {
	// Paths are the files' paths, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any file's check may read.
	Root *dagger.Directory
}

// Document returns the Markdown file at path.
// +get
func (d *Documents) Document(ctx context.Context, path string) (*Document, error) {
	source, err := collection.Source(ctx, d.Root, documentsFiles, path)
	if err != nil {
		return nil, err
	}

	return &Document{Path: path, Source: source}, nil
}

// Document is one hand-written Markdown file.
type Document struct {
	// Path is the file's path, relative to the workspace.
	Path string
	// Source holds the file and ShellCheck's configuration.
	Source *dagger.Directory
}

// ShellBlocks fails when ShellCheck finds a problem in a shell block of the Markdown file.
//
// A reader pastes such a block as it is, so it is held to what a script is. Each
// is a script of its own, in the shell its fence names, bash for one that says
// only shell, under the .shellcheckrc that governs the Markdown file. The check
// could not run when that holds what ShellCheck does not know, as the check of
// a script could not. A file with no shell block passes. Its receipt examines
// the file, and finds each problem at its line there.
// +check
func (d *Document) ShellBlocks(ctx context.Context) error {
	version, err := shellcheck.New().Pinned(ctx)
	run := outcome.NewRun("shellcheck", version)

	if err == nil {
		err = d.examine(ctx, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// examine runs ShellCheck on the file's shell blocks and fills run with what it
// found, and returns why it could not run, if it could not.
func (d *Document) examine(ctx context.Context, run *sarif.Run) error {
	contents, err := d.Source.File(d.Path).Contents(ctx)
	if err != nil {
		return fmt.Errorf("read %s: %w", d.Path, err)
	}

	outcome.Reported(run, outcome.KindFile, d.Path)

	blocks := scripts(contents)
	if len(blocks) == 0 {
		run.Results = []*sarif.Result{}
		run.Invocations[0].WithExecutionSuccessful(true)

		return nil
	}

	source := d.Source
	files := make([]string, len(blocks))

	for i, block := range blocks {
		// Beside the Markdown file, so the same .shellcheckrc governs it.
		files[i] = d.Path + "." + strconv.Itoa(i) + ".sh"
		source = source.WithNewFile(files[i], block)
	}

	if err := check(ctx, run, source, "", files); err != nil {
		return err
	}

	for _, r := range run.Results {
		r.Locations[0].PhysicalLocation.ArtifactLocation.WithURI(d.Path)
	}

	return nil
}

// shellBlock is a fenced shell block in Markdown.
var shellBlock = fenced.Block(script.ShellBlockLanguages...)

// scripts returns the shell blocks of contents, a Markdown file, each as a
// script whose lines have the numbers they have in the file: a first line that
// tells ShellCheck the shell, then empty ones up to the block's own. A fence
// takes a line above its block, so there is always room for the first.
func scripts(contents string) []string {
	var out []string

	for _, m := range shellBlock.FindAllStringSubmatchIndex(contents, -1) {
		words := strings.Fields(strings.TrimLeft(contents[m[2]:m[3]], "`"))
		if !slices.Contains(script.ShellBlockLanguages, words[0]) {
			// Another language whose name starts with a shell's, as shellsession.
			continue
		}

		shell := words[0]
		if shell == "shell" {
			shell = "bash"
		}

		out = append(out, "# shellcheck shell="+shell+
			strings.Repeat("\n", strings.Count(contents[:m[4]], "\n"))+contents[m[4]:m[5]])
	}

	return out
}
