// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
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
// The width is Prettier's printWidth, so code and prose share one. As
// markdownlint's line-length rule allows, a line with no space past the width,
// such as one long URL, passes, since no line break can shorten it; any other
// breaks with a backslash.
// +check
func (*MarkdownlintCli2Validate) ShellWidth(ctx context.Context, ws *dagger.Workspace) error {
	src := shellWidthFiles.Source(ws)

	config, err := src.File(prettierConfig).Contents(ctx)
	if err != nil {
		return fmt.Errorf("read %s: %w", prettierConfig, err)
	}

	width, err := printWidth(config)
	if err != nil {
		return err
	}

	files, err := workspace.Authored(ctx, src, "**/*.md")
	if err != nil {
		return err
	}

	var errs []error

	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		for _, w := range wideShellLines(contents, width) {
			errs = append(errs, fmt.Errorf("%s:%d: a shell line %d characters wide, past %d: "+
				"break it with a backslash", file, w.line, w.width, width))
		}
	}

	return errors.Join(errs...)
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
