// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package workspace reads this workspace for the engine: which files are its
// sources, and which of those a pin transformer is built from.
//
// It is a Go package, not a Dagger module, so a function can pass it a
// callback. Its types are the core API's, which every module's unified client
// bindings alias.
package workspace

import "dagger.io/dagger/core"

// Sources returns the workspace's files: everything but .git and what
// .gitignore ignores.
func Sources(ws *core.Workspace) *core.Directory {
	return ws.Directory("/", core.WorkspaceDirectoryOpts{
		Exclude:   []string{".git"},
		Gitignore: true,
	})
}

// Repository returns the files of source that a pin transformer is built from:
// all but any .dagger directory or node_modules directory. A .dagger directory
// holds a Dagger module's code, which never affects a transformer, and
// node_modules holds npm installs, which belong in containers; leaving both out
// keeps an edit to either from invalidating the build.
func Repository(source *core.Directory) *core.Directory {
	return source.Filter(core.DirectoryFilterOpts{
		Exclude: []string{"**/.dagger", "**/node_modules"},
	})
}
