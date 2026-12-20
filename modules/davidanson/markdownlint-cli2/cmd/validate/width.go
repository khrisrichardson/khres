// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/outcome"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/markdownlint-cli2-validate/internal/dagger"
)

const (
	// prettierConfig is Prettier's configuration, whose printWidth is the
	// width Markdown's prose is wrapped at.
	prettierConfig = ".prettierrc.yaml"
	// defaultPrintWidth is Prettier's printWidth when its configuration sets
	// none.
	defaultPrintWidth = 80
)

// shellWidthFiles is what ShellWidth reads: the Markdown, Prettier's
// configuration, and .gitattributes, which says which Markdown is generated.
var shellWidthFiles = declaration.Files{
	Inputs: []string{"**/*.md", prettierConfig, declaration.Attributes},
}

// ShellWidth fails when a shell block in hand-written Markdown has a line past Prettier's width.
//
// shfmt, which formats those blocks, keeps a script's lines as written and
// never wraps one, so a long command runs off the page a reader sees it on.
// The width is Prettier's printWidth, so code and prose share one, and
// Prettier's default without its configuration. As markdownlint's line-length
// rule allows, a line with no space past the width, such as one long URL,
// passes, since no line break can shorten it; any other breaks with a
// backslash. A workspace with no hand-written Markdown gives it nothing to
// examine, which is no pass.
// +check
func (*MarkdownlintCli2Validate) ShellWidth(ctx context.Context, ws *dagger.Workspace) error {
	run, err := shellWidths(ctx, shellWidthFiles.Source(ws))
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

// shellWidths returns ShellWidth's receipt for src: the hand-written Markdown
// it examined, and each shell line past the width as a result. It returns why
// it could not run, if it could not.
func shellWidths(ctx context.Context, src *core.Directory) (*sarif.Run, error) {
	version, err := module.Version(ctx)
	run := outcome.NewRun(shellWidth, version)

	if err != nil {
		return run, err
	}

	width, err := widthOf(ctx, src)
	if err != nil {
		return run, err
	}

	files, err := attributesdirectory.Authored(ctx, src, "**/*.md")
	if err != nil {
		return run, err
	}

	run.Results = []*sarif.Result{}

	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return run, fmt.Errorf("read %s: %w", file, err)
		}

		run.AddDistinctArtifact(file)

		for _, w := range wideShellLines(contents, width) {
			run.Results = append(run.Results, wideResult(file, w, width))
		}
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

// widthOf returns the printWidth src's Prettier configuration sets, or
// Prettier's default when src has none, as Prettier formats without one.
func widthOf(ctx context.Context, src *core.Directory) (int, error) {
	found, err := src.Exists(ctx, prettierConfig)
	if err != nil {
		return 0, err
	}

	if !found {
		return defaultPrintWidth, nil
	}

	config, err := src.File(prettierConfig).Contents(ctx)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", prettierConfig, err)
	}

	return printWidth(config)
}

// printWidth returns the printWidth config, Prettier's YAML configuration,
// sets, or Prettier's default.
func printWidth(config string) (int, error) {
	var c struct {
		PrintWidth int `yaml:"printWidth"`
	}
	// Lenient: Prettier owns its configuration's keys, and this reads only printWidth.
	if err := yaml.Unmarshal([]byte(config), &c); err != nil {
		return 0, fmt.Errorf("parse %s: %w", prettierConfig, err)
	}

	if c.PrintWidth == 0 {
		return defaultPrintWidth, nil
	}

	return c.PrintWidth, nil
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

	var open string // the fence of the block a line is in, or "" outside one

	shell := false

	for i, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if open == "" {
			if fence := fenceOf(trimmed); fence != "" {
				open = fence
				info := strings.Fields(trimmed[len(fence):])
				shell = len(info) > 0 && slices.Contains(script.ShellBlockLanguages, info[0])
			}

			continue
		}

		if closes(trimmed, open) {
			open = ""

			continue
		}

		if !shell {
			continue
		}

		if n, past := columns(line, width); n > width && strings.ContainsAny(past, " \t") {
			out = append(out, wideLine{line: i + 1, width: n})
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

// fenceOf returns the fence line opens a code block with, three or more
// backticks or tildes, or "" when it opens none.
func fenceOf(line string) string {
	for _, c := range []string{"`", "~"} {
		n := len(line) - len(strings.TrimLeft(line, c))
		if n >= 3 {
			return line[:n]
		}
	}

	return ""
}

// closes reports whether line closes the block fence opened: a fence of the
// same character, at least as long, with nothing after it.
func closes(line, fence string) bool {
	line = strings.TrimRight(line, " \t")

	return len(line) >= len(fence) && strings.Trim(line, fence[:1]) == ""
}
