// Package main is a Dagger module that checks the workspace's Dagger modules:
// their names, no empty directories, and that no two generators claim the
// same part of a file.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"sort"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/dagger-validate/internal/dagger"
)

// DaggerValidate checks that the workspace is what Dagger and git both see.
type DaggerValidate struct{}

// emptyDirectoriesFiles is what EmptyDirectories reads: every path.
var emptyDirectoriesFiles = declaration.Files{Inputs: declaration.AllFiles}

// EmptyDirectories fails when the workspace has an empty directory.
//
// It fails too when it could not list the workspace.
//
// Dagger's cache keys a directory by its whole tree, empty directories
// included, but git stores no empty directory. A checkout holding one is
// therefore a different input from every clone of the same commit, so neither
// reuses the other's cache: a clone re-runs every check that reads the
// workspace, though every file matches. Its receipt examines each directory
// and finds each empty one; a workspace with none examined nothing.
// +check
func (*DaggerValidate) EmptyDirectories(ctx context.Context, ws *dagger.Workspace) error {
	src := emptyDirectoriesFiles.Source(ws)

	return keep(ctx, "dagger-validate empty-directories", func(run *sarif.Run) error {
		paths, err := src.Glob(ctx, "**")
		if err != nil {
			return err
		}

		judgeDirectories(run, paths)

		return nil
	})
}

// judgeDirectories fills run from paths, every path of the workspace, as
// Directory.glob reports them: the directories examined, and each empty one.
func judgeDirectories(run *sarif.Run, paths []string) {
	var directories []string

	for _, p := range paths {
		if dir, ok := strings.CutSuffix(p, "/"); ok {
			directories = append(directories, dir)
		}
	}

	empty := emptyDirectories(paths)
	found := make([]finding, 0, len(empty))

	for _, dir := range empty {
		found = append(found, finding{
			file: strings.TrimSuffix(dir, "/"),
			message: "git stores no empty directory, so this one makes the checkout a different " +
				"Dagger input from its clones: remove it",
		})
	}

	outcome.Reported(run, outcome.KindDirectory, directories...)
	judge(run, "empty-directory", found)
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
