// Package main is a Dagger module that checks the workspace's Dagger modules:
// their names, their projects' READMEs, the frameworks their toolchain records
// name, no empty directories, and that no two generators claim the same part of
// a file.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/dagger-validate/internal/dagger"
)

// DaggerValidate checks that the workspace is what Dagger and git both see.
type DaggerValidate struct{}

// emptyDirectoriesFiles is what EmptyDirectories reads: every path.
var emptyDirectoriesFiles = declaration.Files{Inputs: declaration.AllFiles}

// EmptyDirectories fails when the workspace has an empty directory.
//
// Dagger's cache keys a directory by its whole tree, empty directories
// included, but git stores no empty directory. A checkout holding one is
// therefore a different input from every clone of the same commit, so neither
// reuses the other's cache: a clone re-runs every check that reads the
// workspace, though every file matches.
// +check
func (*DaggerValidate) EmptyDirectories(ctx context.Context, ws *dagger.Workspace) error {
	paths, err := emptyDirectoriesFiles.Source(ws).Glob(ctx, "**")
	if err != nil {
		return err
	}

	if empty := emptyDirectories(paths); len(empty) > 0 {
		return fmt.Errorf(
			"git stores no empty directory, so these make this checkout a different "+
				"Dagger input from its clones; remove them:\n%s",
			strings.Join(empty, "\n"),
		)
	}

	return nil
}

// emptyDirectories returns the directories among paths that contain nothing.
// Directories end in a slash, as Directory.glob reports them.
func emptyDirectories(paths []string) []string {
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)

	var empty []string

	for i, p := range sorted {
		if !strings.HasSuffix(p, "/") {
			continue
		}
		// Sorted, anything inside p comes right after it.
		if i+1 == len(sorted) || !strings.HasPrefix(sorted[i+1], p) {
			empty = append(empty, p)
		}
	}

	return empty
}
