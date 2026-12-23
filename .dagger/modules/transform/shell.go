// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"strconv"

	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown/fenced"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	shellscript "github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/transform/internal/dagger"
	"dagger/transform/internal/dagger/clients/shfmt"
)

// shellBlock is a fenced shell block in Markdown, without its fence's indent:
// its opening fence, its script, and its closing fence.
var shellBlock = fenced.Block(shellscript.ShellBlockLanguages...)

// shellBlocksDir is where the shell blocks of Markdown files are staged, one
// file per block under each Markdown file's path, for shfmt to format.
const shellBlocksDir = ".shell-blocks"

// shellBlocksFormat formats the shell blocks of every hand-written Markdown
// file with the pinned shfmt, as it formats a script, so their comments align
// as a script's do. A block that does not parse fails, naming its file,
// and so does a tree with none.
func shellBlocksFormat(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	files, err := attributesdirectory.Authored(ctx, source, "**/*.md")
	if err != nil {
		return nil, err
	}

	contents := map[string]string{}
	staged := source

	var scripts []string

	for _, file := range files {
		in, err := source.File(file).Contents(ctx)
		if err != nil {
			return nil, err
		}

		blocks := shellBlock.FindAllStringSubmatch(in, -1)
		if len(blocks) == 0 {
			continue
		}

		contents[file] = in
		for i, m := range blocks {
			script := blockScript(file, i)
			staged = staged.WithNewFile(script, m[2])
			scripts = append(scripts, script)
		}
	}

	if len(scripts) == 0 {
		return nil, errNoFiles("shell block in a hand-written Markdown file")
	}

	formatted := staged.WithChanges(shfmt.New(shfmt.ShfmtOpts{
		Source: staged, Args: append([]string{flagWrite}, scripts...),
	}).Changes())
	out := source

	for _, file := range files {
		in, ok := contents[file]
		if !ok {
			continue
		}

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
	return path.Join(shellBlocksDir, file, strconv.Itoa(i)+".sh")
}
