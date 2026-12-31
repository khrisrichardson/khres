// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"dagger.io/dagger/core"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown"
	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown/fenced"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/markdownlint-cli2-validate/internal/dagger"
	"dagger/markdownlint-cli2-validate/internal/dagger/clients/prettier"
)

// widthPath is where widthScript is mounted.
const widthPath = "/width.mjs"

// widthScript prints the printWidth Prettier formats a file with.
//
//go:embed width.mjs
var widthScript string

// prettierConfigs match the files Prettier takes a file's options from.
var prettierConfigs = []string{
	"**/.prettierrc*", "**/prettier.config.*", "**/package.json", "**/.editorconfig",
}

// documentsFiles is what the check of each Markdown file reads: the file, and
// Prettier's configuration, whose printWidth is the width its shell blocks are
// held to.
var documentsFiles = declaration.Files{
	Collection: markdown.Files,
	Inputs:     prettierConfigs,
}

// Documents returns the workspace's hand-written Markdown, each file checked
// by a check of its own that holds only the file and Prettier's configuration.
func (*MarkdownlintCli2Validate) Documents(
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
	// Source holds the file and Prettier's configuration.
	Source *dagger.Directory
}

// ShellWidth fails when a shell block in the Markdown file has a line past Prettier's width.
//
// shfmt, which formats those blocks, keeps a script's lines as written and
// never wraps one, so a long command runs off the page a reader sees it on.
// The width is the one Prettier formats the file with, so code and prose share
// one: its printWidth, from any configuration Prettier reads, or its default
// without one. A configuration Prettier cannot read is why it could not run,
// such as one that imports a package, or a file the check does not hold. As
// markdownlint's line-length rule allows, a line with no space past the width,
// such as one long URL, passes, since no line break can shorten it; any other
// breaks with a backslash. Its source holds only the file and Prettier's
// configuration, so a change to any other file of the workspace leaves the
// check as it was.
// +check
func (d *Document) ShellWidth(ctx context.Context) error {
	run, err := shellWidths(ctx, d.Source, d.Path)
	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// shellWidth is the name ShellWidth's receipt gives the check that judged,
// which runs no tool but this module's own code.
const shellWidth = "markdownlint-cli2-validate shell-width"

// shellWidths returns ShellWidth's receipt for file, a Markdown file of src:
// the file, examined, and each shell line past the width as a result. It
// returns why it could not run, if it could not.
func shellWidths(ctx context.Context, src *core.Directory, file string) (*sarif.Run, error) {
	version, err := module.Version(ctx)
	run := outcome.NewRun(shellWidth, version)

	if err != nil {
		return run, err
	}

	contents, err := src.File(file).Contents(ctx)
	if err != nil {
		return run, fmt.Errorf("read %s: %w", file, err)
	}

	width, err := widthOf(ctx, src, file)
	if err != nil {
		return run, err
	}

	outcome.Reported(run, outcome.KindFile, file)

	run.Results = []*sarif.Result{}
	for _, w := range wideShellLines(contents, width) {
		run.Results = append(run.Results, wideResult(file, w, width))
	}

	run.Invocations[0].WithExecutionSuccessful(true)

	return run, nil
}

// wideResult returns the result of w, a shell line of file wider than width.
func wideResult(file string, w wideLine, width int) *sarif.Result {
	return sarif.NewRuleResult("shell-width").
		WithMessage(sarif.NewTextMessage(fmt.Sprintf("a shell line %d characters wide, "+
			"past %d: break it with a backslash", w.width, width))).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(file)).
				WithRegion(sarif.NewRegion().WithStartLine(w.line)))})
}

// widthOf returns the width Prettier formats file with, a file of src: its
// printWidth, from whichever configuration governs the file, or its default.
// Prettier says which itself, since it reads its configuration from many files,
// and JavaScript among them. So one it cannot read is an error that names it.
func widthOf(ctx context.Context, src *core.Directory, file string) (int, error) {
	// The width follows the file's name, not what it holds.
	ctr := prettier.New(prettier.PrettierOpts{
		Source: src.Filter(core.DirectoryFilterOpts{Exclude: []string{tree.Exactly(file)}}),
	}).Ctr()

	entrypoint, err := ctr.Entrypoint(ctx)
	if err != nil {
		return 0, err
	}

	args := append([]string{"node", widthPath}, entrypoint...)

	printed, err := ctr.WithNewFile(widthPath, widthScript).
		WithExec(append(args, file)).Stdout(ctx)
	if exited, ok := errors.AsType[*core.ExecError](err); ok {
		return 0, fmt.Errorf("ask Prettier for the width of %s: %s",
			file, strings.TrimSpace(exited.Stderr))
	}

	if err != nil {
		return 0, fmt.Errorf("ask Prettier for the width of %s: %w", file, err)
	}

	return printWidth(strings.TrimSpace(printed))
}

// noWidth is the printWidth of a file whose .editorconfig turns its line length
// off, as JavaScript prints it.
const noWidth = "Infinity"

// printWidth returns the printWidth printed is, as widthScript prints it. It
// fails for one that is no width, which Prettier would format nothing with.
func printWidth(printed string) (int, error) {
	if printed == noWidth {
		return math.MaxInt, nil
	}

	width, err := strconv.Atoi(printed)
	if err != nil || width <= 0 {
		return 0, fmt.Errorf("the configuration of Prettier sets a printWidth of %q: "+
			"want a whole number above 0", printed)
	}

	return width, nil
}

// wideLine is a line of a Markdown file, by its number, and its width.
type wideLine struct {
	line, width int
}

// wideShellLines returns the lines of the shell blocks of md, a Markdown file,
// wider than width, as columns counts them, but those with no space past it,
// in order.
func wideShellLines(md string, width int) []wideLine {
	var out []wideLine

	lines := strings.Split(md, "\n")

	for _, b := range fenced.Blocks(md, script.ShellBlockLanguages...) {
		first := b.Line - 1

		for i, line := range lines[first : first+strings.Count(b.Body, "\n")] {
			if n, past := columns(line, width); n > width && strings.ContainsAny(past, " \t") {
				out = append(out, wideLine{line: b.Line + i, width: n})
			}
		}
	}

	return out
}

// tabStop is how many columns apart GitHub draws a code block's tab stops.
const tabStop = 8

// columns returns how many columns line takes as GitHub draws it, a tab
// reaching the next tab stop, and the text of line past column width.
func columns(line string, width int) (n int, past string) {
	cut := len(line)
	for i, r := range line {
		if n >= width && cut == len(line) {
			cut = i
		}

		if r == '\t' {
			n += tabStop - n%tabStop
		} else {
			n++
		}
	}

	return n, line[cut:]
}
