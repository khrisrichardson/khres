// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package script states the workspace's hand-written shell scripts as a
// collection, each script an item a check runs for on its own, and registers
// it with the engine's discovery. A shell script is a file shfmt -f may take
// for one, by a shell's extension or a shebang, as the engine's
// discovery.ShellScripts finds them.
//
// It rests on the engine's discovery, tree and workspace packages, and reads
// a tree.Tree, with no Dagger in it.
package script

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// Files are the workspace's hand-written shell scripts, each keyed by its
// path: every file shfmt -f may take for one, by a shell's extension or a
// shebang, that .gitattributes does not mark generated. An item reads its own
// file.
const Files = "shell:script-files"

//nolint:gochecknoinits // an owner registers its collection in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Files,
		From:     []string{workspace.ShellScripts, workspace.Attributes},
		Within:   []string{workspace.ShellScripts, workspace.Attributes},
		Items:    items,
	})
}

// items returns the hand-written shell scripts of source, each keyed by its
// path and reading only itself: the files discovery.ShellScripts finds that
// .gitattributes does not mark generated.
func items(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	patterns, err := discovery.ShellScripts(ctx, source)
	if err != nil {
		return nil, err
	}

	files, err := workspace.AuthoredIn(ctx, source, patterns...)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(files))
	for _, f := range files {
		out[f] = []string{f}
	}

	return out, nil
}
