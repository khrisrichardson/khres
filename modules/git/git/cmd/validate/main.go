// Package main is a Dagger module that checks the workspace for what Git leaves
// behind.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/git-validate/internal/dagger"
)

// GitValidate checks the workspace for what Git leaves behind.
type GitValidate struct{}

// conflictMarkersFiles is what ConflictMarkers reads: every file, since a
// conflict may be left in any.
var conflictMarkersFiles = declaration.Files{Inputs: declaration.AllFiles}

// ConflictMarkers fails when a file holds a conflict marker Git left.
//
// A line that is a conflict marker alone, or one followed by a space and a
// label, is one: the start of our side, the base, in diff3 style, or the end of
// theirs. The line between the sides is not looked for, since Markdown
// underlines a heading with it, and a binary file is skipped. Each marker is
// printed with its file and line.
// +check
func (*GitValidate) ConflictMarkers(ctx context.Context, ws *dagger.Workspace) (rerr error) {
	dir, err := os.MkdirTemp("", "workspace")
	if err != nil {
		return err
	}
	defer func() { rerr = errors.Join(rerr, os.RemoveAll(dir)) }()

	if _, err = conflictMarkersFiles.Source(ws).Export(ctx, dir); err != nil {
		return fmt.Errorf("export the workspace: %w", err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	defer func() { rerr = errors.Join(rerr, root.Close()) }()

	files := root.FS()

	var found []string

	err = fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}

		contents, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}

		found = append(found, conflicts(path, contents)...)

		return nil
	})
	if err != nil {
		return fmt.Errorf("read the workspace: %w", err)
	}

	if len(found) > 0 {
		return errors.New("conflict markers left by Git:\n" + strings.Join(found, "\n"))
	}

	return nil
}
