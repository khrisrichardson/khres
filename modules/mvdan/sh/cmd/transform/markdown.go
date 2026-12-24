// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown/fenced"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/shfmt-transform/internal/dagger"
)

const (
	// markdowns matches the Markdown files whose shell blocks Markdown formats.
	markdowns = "**/*.md"
	// editorConfigs matches the files shfmt takes a script's style from.
	editorConfigs = "**/.editorconfig"
	// blocksDir is where the shell blocks of Markdown files are staged, one file
	// per block under each Markdown file's path, for shfmt to format.
	blocksDir = ".shell-blocks"
)

// markdownFiles is what Markdown reads and lays out: the Markdown files. It
// also reads .gitattributes, which says which are generated, and what shfmt
// reads its style from.
var markdownFiles = declaration.Files{
	Inputs: []string{declaration.AttributesFiles, editorConfigs, markdowns},
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{markdowns}, Part: declaration.Layout(),
	}},
}

// shellBlock is a fenced shell block in Markdown.
var shellBlock = fenced.Block(script.ShellBlockLanguages...)

// Markdown formats the shell blocks of every hand-written Markdown file.
//
// shfmt formats each block as it formats a script, so their comments align as
// a script's do. Markdown leaves the rest of the file to the formatters of what
// it holds. It fails naming the file and line of what does not parse, and when
// it finds no block. Its stale check fails when a block is not formatted.
// +generate
func (*ShfmtTransform) Markdown(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, markdownFiles, &cs, &err)

	source := markdownFiles.Source(ws)

	files, err := attributesdirectory.Authored(ctx, source, markdowns)
	if err != nil {
		return nil, err
	}

	contents := map[string]string{}
	staged := source

	var scripts []string

	places := map[string]place{}

	for _, file := range files {
		in, readErr := source.File(file).Contents(ctx)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", file, readErr)
		}

		for i, m := range shellBlock.FindAllStringSubmatchIndex(in, -1) {
			contents[file] = in
			block := blockScript(file, i)
			staged = staged.WithNewFile(block, in[m[4]:m[5]])
			scripts = append(scripts, block)
			places[block] = place{file, strings.Count(in[:m[4]], "\n")}
		}
	}

	if len(scripts) == 0 {
		return nil, formatter.Generator("markdown").
			FoundNo(ctx, "shell block in a hand-written Markdown file")
	}

	changes, err := written(staged, scripts).Sync(ctx)
	if err != nil {
		if failed, ok := errors.AsType[*dagger.ExecError](err); ok {
			err = errors.Join(blockErrors(failed.Stderr, places), err)
		}

		return nil, err
	}

	formatted := staged.WithChanges(changes)
	out := source

	for file, in := range contents {
		got, err := fenced.Splice(in, shellBlock, func(i int, _ string) (string, error) {
			return formatted.File(blockScript(file, i)).Contents(ctx)
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if got != in {
			out = out.WithNewFile(file, got)
		}
	}

	return out.Changes(source), nil
}

// blockScript returns where the i-th shell block of the Markdown file is
// staged.
func blockScript(file string, i int) string {
	return path.Join(blocksDir, file, strconv.Itoa(i)+".sh")
}

// A place is where a staged block is from: its Markdown file, and how many
// lines of the file come before the block's own first.
type place struct {
	file   string
	before int
}

// scriptError is an error of shfmt's in a script, on a line of its own: the
// script, the line, and the column and what is wrong there.
var scriptError = regexp.MustCompile(`(?m)^(.+?):(\d+):(\d+: .+)$`)

// blockErrors returns the errors in stderr, what shfmt printed, each at the
// line of the Markdown file that places says its script is from.
func blockErrors(stderr string, places map[string]place) error {
	var errs []error

	for _, m := range scriptError.FindAllStringSubmatch(stderr, -1) {
		at, ok := places[m[1]]
		line, err := strconv.Atoi(m[2])

		if ok && err == nil {
			errs = append(errs, fmt.Errorf("%s:%d:%s", at.file, at.before+line, m[3]))
		}
	}

	return errors.Join(errs...)
}
