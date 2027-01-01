// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package markdown registers hand-written Markdown with the engine's discovery.
//
// It registers Files, the Markdown as a collection, each file an item a check
// runs for on its own.
//
// It rests on the engine's discovery, git attributes and tree packages, and
// reads a tree.Tree, with no Dagger in it.
package markdown

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Files are the workspace's hand-written Markdown files, each keyed by its
// path: every file with Markdown's extension that .gitattributes does not mark
// generated. An item reads its own file.
const Files = "markdown:files"

// pattern matches the files markdownlint-cli2 takes for Markdown, by its
// extension.
const pattern = "**/*.md"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     []string{pattern, declaration.AttributesFiles},
		Within:   []string{pattern, declaration.AttributesFiles},
		Items:    items,
	})
}

// items returns the hand-written Markdown of source, each file keyed by its
// path and reading only itself: the files with Markdown's extension that
// .gitattributes does not mark generated.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := attributes.AuthoredIn(ctx, source, pattern)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(files))
	for _, f := range files {
		out[f] = []string{tree.Exactly(f)}
	}

	return out, nil
}
