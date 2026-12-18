// Package main is a Dagger module that checks the workspace for what a working
// tree leaves behind that should never reach a commit.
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

// GitValidate checks the workspace for what a working tree leaves behind that
// should never reach a commit.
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
func (*GitValidate) ConflictMarkers(ctx context.Context, ws *dagger.Workspace) error {
	found, err := find(ctx, ws, conflictMarkersFiles, conflicts)
	if err != nil {
		return err
	}

	if len(found) > 0 {
		return errors.New("conflict markers left by Git:\n" + strings.Join(found, "\n"))
	}

	return nil
}

// executablesFiles is what Executables reads: every file, since a build may
// leave its binary in any directory.
var executablesFiles = declaration.Files{Inputs: declaration.AllFiles}

// Executables fails when the workspace holds an executable binary.
//
// A go build without -o leaves one in its module's directory. A binary is
// known by its magic number, ELF, Mach-O or PE, not by its name or its mode,
// so one is found whatever its directory names it. A binary that .gitignore
// ignores is not read. Each binary is printed with its format.
// +check
func (*GitValidate) Executables(ctx context.Context, ws *dagger.Workspace) error {
	found, err := find(ctx, ws, executablesFiles, func(path string, contents []byte) []string {
		if format := executable(contents); format != "" {
			return []string{path + ": " + format}
		}

		return nil
	})
	if err != nil {
		return err
	}

	if len(found) > 0 {
		return errors.New("executable binaries in the workspace:\n" + strings.Join(found, "\n"))
	}

	return nil
}

// find returns what of reports in each regular file of the files of ws that
// files declares, given its path and its contents.
func find(
	ctx context.Context,
	ws *dagger.Workspace,
	files declaration.Files,
	of func(path string, contents []byte) []string,
) (found []string, rerr error) {
	dir, err := os.MkdirTemp("", "workspace")
	if err != nil {
		return nil, err
	}
	defer func() { rerr = errors.Join(rerr, os.RemoveAll(dir)) }()

	if _, err = files.Source(ws).Export(ctx, dir); err != nil {
		return nil, fmt.Errorf("export the workspace: %w", err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}

	defer func() { rerr = errors.Join(rerr, root.Close()) }()

	tree := root.FS()

	err = fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}

		contents, err := fs.ReadFile(tree, path)
		if err != nil {
			return err
		}

		found = append(found, of(path, contents)...)

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the workspace: %w", err)
	}

	return found, nil
}
