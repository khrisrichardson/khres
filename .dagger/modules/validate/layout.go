// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/kustomize"
	"dagger/validate/layout"
)

// layoutFiles is what Layout reads: the modules dagger.toml records, which
// say which projects run, and what each project holds.
var layoutFiles = declaration.Files{
	Inputs: []string{declaration.Config, project.Root + "/**"},
}

// Layout fails when a project's README is missing or lacks a section's markers.
//
// This repository keeps one project per upstream repository, at
// modules/<owner>/<repo>. Each has a README, where a reviewer starts, and
// transform/docs fills its sections only between their BEGIN and END markers,
// so a project's README holds the markers of every section it can fill:
// running, for a project with modules or a KRM function, modules, for one with
// modules, and library, for one with Go packages others import. Where a module
// lies says nothing about it, so its place is not checked. The library modules
// assume none of this; it is this repository's own. Its receipt examines each
// project, and finds each missing README, at the project, and each missing
// section, at its README.
// +check
func (*Validate) Layout(ctx context.Context, ws *dagger.Workspace) error {
	source := layoutFiles.Source(ws)

	return keep(ctx, "validate layout", func(run *sarif.Run) error {
		functions, err := functionDirs(ctx, source)
		if err != nil {
			return err
		}

		judged, found, err := layout.Lacking(ctx, treedirectory.Tree{Directory: source}, functions)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindDirectory, judged...)
		judge(run, found)

		return nil
	})
}

// functionDirs returns the directory of each KRM function of source, as the
// kustomize module finds them.
func functionDirs(ctx context.Context, source *dagger.Directory) ([]string, error) {
	functions, err := kustomize.New().Functions(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("find the KRM functions: %w", err)
	}

	dirs := make([]string, 0, len(functions))

	for i := range functions {
		root, err := functions[i].Root(ctx)
		if err != nil {
			return nil, err
		}

		dirs = append(dirs, root)
	}

	return dirs, nil
}
