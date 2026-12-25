// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/validate/finding"
	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/kustomize"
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
		contents, err := source.Glob(ctx, project.Dir("*/*/*"))
		if err != nil {
			return err
		}

		holds, err := projectHoldings(ctx, source)
		if err != nil {
			return err
		}

		var (
			judged []string
			found  []finding.Finding
		)

		for _, dir := range project.Dirs(contents) {
			lacks, err := holds.findings(ctx, source, dir)
			if err != nil {
				return err
			}

			judged = append(judged, dir)
			found = append(found, lacks...)
		}

		outcome.Reported(run, outcome.KindDirectory, judged...)
		judge(run, found)

		return nil
	})
}

// holdings are what the projects hold that runs: the names of each one's
// modules, by its directory, and the directory of each with a KRM function.
type holdings struct {
	modules   map[string][]string
	functions map[string]bool
}

// projectHoldings returns what the projects of source hold that runs: the
// modules dagger.toml records, and the KRM functions, as the kustomize module
// finds them.
func projectHoldings(ctx context.Context, source *dagger.Directory) (holdings, error) {
	config, err := source.File(declaration.Config).Contents(ctx)
	if err != nil {
		return holdings{}, err
	}

	dirs, err := daggertoml.Modules(config)
	if err != nil {
		return holdings{}, err
	}

	functions, err := kustomize.New().Functions(ctx, source)
	if err != nil {
		return holdings{}, fmt.Errorf("find the KRM functions: %w", err)
	}

	h := holdings{modules: project.Modules(dirs), functions: map[string]bool{}}

	for i := range functions {
		root, err := functions[i].Root(ctx)
		if err != nil {
			return holdings{}, err
		}

		h.functions[path.Clean(root)] = true
	}

	return h, nil
}

// findings returns what the project in dir of source lacks: a README, or in it
// the markers of a section the project can fill.
func (h holdings) findings(
	ctx context.Context, source *dagger.Directory, dir string,
) ([]finding.Finding, error) {
	file := path.Join(dir, "README.md")

	exists, err := source.Exists(ctx, file)
	if err != nil {
		return nil, err
	}

	if !exists {
		return []finding.Finding{{
			URI: dir, Rule: "readme-missing",
			Message: "no README.md; write one saying what the project is for here",
		}}, nil
	}

	readme, err := source.File(file).Contents(ctx)
	if err != nil {
		return nil, err
	}

	goFiles, err := source.Glob(ctx, path.Join(dir, project.GoFiles))
	if err != nil {
		return nil, fmt.Errorf("find the library of %s: %w", dir, err)
	}

	return missingSections(file, readme, project.Sections(
		len(h.modules[dir]) > 0, h.functions[dir], len(project.Library(dir, goFiles)) > 0,
	)), nil
}

// missingSections returns a finding for each of sections whose BEGIN or END
// marker readme, the contents of file, lacks, at file.
func missingSections(file, readme string, sections []string) []finding.Finding {
	var out []finding.Finding

	for _, s := range sections {
		begin, end := "<!-- BEGIN "+s+" -->", "<!-- END "+s+" -->"
		if !strings.Contains(readme, begin) || !strings.Contains(readme, end) {
			out = append(out, finding.Finding{
				URI: file, Rule: "readme-lacks-section",
				Message: fmt.Sprintf("no %s section; add %s and %s where it goes", s, begin, end),
			})
		}
	}

	return out
}
