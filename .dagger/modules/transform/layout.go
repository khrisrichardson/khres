// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/transform/internal/dagger"
)

// modulesDir is the directory holding the repository's projects, one per
// upstream repository: modules/<owner>/<repo>. It is this repository's own
// layout, which only its own modules read; the library modules find what they
// need from dagger.toml and what each module declares.
const modulesDir = "modules"

// projectOf returns the name of the project that p is, or is in, such as o/r
// for modules/o/r/cmd/tool, and false for a path in no project.
func projectOf(p string) (string, bool) {
	parts := strings.Split(path.Clean(p), "/")
	if len(parts) < 3 || parts[0] != modulesDir {
		return "", false
	}

	return parts[1] + "/" + parts[2], true
}

// projectDir returns the directory of the project named name, such as
// modules/o/r for o/r.
func projectDir(name string) string {
	return path.Join(modulesDir, name)
}

// The sections of a project's README that transform/docs fills.
const (
	modulesSection = "modules"
	librarySection = "library"
	runningSection = "running"
)

// layoutFiles is what Layout reads: the modules dagger.toml records, which
// say which projects run, and what each project holds.
var layoutFiles = declaration.Files{
	Inputs: []string{declaration.Config, modulesDir + "/**"},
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
func (*Transform) Layout(ctx context.Context, ws *dagger.Workspace) error {
	source := layoutFiles.Source(ws)

	return keep(ctx, "transform layout", func(run *sarif.Run) error {
		t := &tables{source: source}

		contents, err := source.Glob(ctx, projectDir("*/*/*"))
		if err != nil {
			return err
		}

		projects := projectsOf(contents)

		var (
			judged []string
			found  []finding
		)

		for _, project := range projects {
			lacks, err := t.projectFindings(ctx, project)
			if err != nil {
				return err
			}

			judged = append(judged, project)
			found = append(found, lacks...)
		}

		outcome.Reported(run, outcome.KindDirectory, judged...)
		judge(run, found)

		return nil
	})
}

// projectsOf returns, sorted, the directory of each project that holds one of
// paths.
func projectsOf(paths []string) []string {
	var out []string

	for _, p := range paths {
		if name, ok := projectOf(p); ok {
			out = append(out, projectDir(name))
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// projectFindings returns what the project in dir lacks: a README, or in it
// the markers of a section the project can fill.
func (t *tables) projectFindings(ctx context.Context, dir string) ([]finding, error) {
	file := path.Join(dir, "README.md")

	exists, err := t.source.Exists(ctx, file)
	if err != nil {
		return nil, err
	}

	if !exists {
		return []finding{{
			dir, "readme-missing",
			"no README.md; write one saying what the project is for here",
		}}, nil
	}

	readme, err := t.source.File(file).Contents(ctx)
	if err != nil {
		return nil, err
	}

	modules, _, function, err := t.runnable(ctx, dir)
	if err != nil {
		return nil, err
	}

	library, err := t.hasLibrary(ctx, dir)
	if err != nil {
		return nil, err
	}

	return missingSections(file, readme, sectionsOf(len(modules) > 0, function, library)), nil
}

// sectionsOf returns the sections a project's README holds: running for a
// project with modules or a KRM function, modules for one with modules, and
// library for one with Go packages others import.
func sectionsOf(modules, function, library bool) []string {
	var out []string
	if modules {
		out = append(out, modulesSection)
	}

	if library {
		out = append(out, librarySection)
	}

	if modules || function {
		out = append(out, runningSection)
	}

	return out
}

// missingSections returns a finding for each of sections whose BEGIN or END
// marker readme, the contents of file, lacks, at file.
func missingSections(file, readme string, sections []string) []finding {
	var out []finding

	for _, s := range sections {
		begin, end := "<!-- BEGIN "+s+" -->", "<!-- END "+s+" -->"
		if !strings.Contains(readme, begin) || !strings.Contains(readme, end) {
			out = append(out, finding{
				file, "readme-lacks-section",
				fmt.Sprintf("no %s section; add %s and %s where it goes", s, begin, end),
			})
		}
	}

	return out
}
