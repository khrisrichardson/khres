// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/layout"

	"dagger/transform/internal/dagger"
)

// ownModules is where this repository keeps the modules of its own, which
// lie outside its projects.
const ownModules = ".dagger/modules"

// The sections of a project's README that transform/docs fills.
const (
	modulesSection = "modules"
	librarySection = "library"
	runningSection = "running"
)

// layoutFiles is what Layout reads: the modules dagger.toml records, and what
// each project holds.
var layoutFiles = declaration.Files{
	Inputs: []string{declaration.Config, layout.Modules + "/**"},
}

// Layout fails when a module or a project breaks this repository's layout.
//
// This repository keeps one project per upstream repository, at
// modules/<owner>/<repo>, and each Dagger module of a project at
// modules/<owner>/<repo>/cmd/<name>, or for a KRM function's, in the .dagger
// directory there; its own modules are in .dagger/modules. Each project has
// a README, where a reviewer starts, and transform/docs fills its sections
// only between their BEGIN and END markers, so a project's README holds the
// markers of every section it can fill: running, for a project with modules
// or a KRM function, modules, for one with modules, and library, for one with
// Go packages under pkg. The library modules assume none of this; it is this
// repository's own.
// +check
func (*Transform) Layout(ctx context.Context, ws *dagger.Workspace) error {
	source := layoutFiles.Source(ws)
	t := &tables{source: source}

	dirs, err := t.moduleDirs(ctx)
	if err != nil {
		return err
	}

	findings := misplaced(dirs)

	contents, err := source.Glob(ctx, layout.Dir("*/*/*"))
	if err != nil {
		return err
	}

	for _, project := range projectsOf(contents) {
		found, err := t.projectFindings(ctx, project)
		if err != nil {
			return err
		}

		findings = append(findings, found...)
	}

	if len(findings) > 0 {
		return fmt.Errorf("these break the repository's layout:\n%s", strings.Join(findings, "\n"))
	}

	return nil
}

// misplaced returns, sorted, each module of dirs, by name, that lies outside
// the repository's projects and its own modules, or in a project but not at
// cmd/<name>.
func misplaced(dirs map[string]string) []string {
	var out []string

	for name, dir := range dirs {
		if layout.Placed(dir) || path.Dir(dir) == ownModules {
			continue
		}

		out = append(out, fmt.Sprintf(
			"%s: module %s lies at neither %s/<owner>/<repo>/cmd/<name> nor %s/<name>",
			dir, name, layout.Modules, ownModules))
	}

	slices.Sort(out)

	return out
}

// projectsOf returns, sorted, the directory of each project that holds one of
// paths.
func projectsOf(paths []string) []string {
	var out []string

	for _, p := range paths {
		if name, ok := layout.Project(p); ok {
			out = append(out, layout.Dir(name))
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// projectFindings returns what the project in dir lacks: a README, or in it
// the markers of a section the project can fill.
func (t *tables) projectFindings(ctx context.Context, dir string) ([]string, error) {
	file := path.Join(dir, "README.md")

	exists, err := t.source.Exists(ctx, file)
	if err != nil {
		return nil, err
	}

	if !exists {
		return []string{dir + ": no README.md; write one saying what the project is for here"}, nil
	}

	readme, err := t.source.File(file).Contents(ctx)
	if err != nil {
		return nil, err
	}

	modules, function, err := t.runnable(ctx, dir)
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
// library for one with Go packages under pkg.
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
// marker readme, the contents of file, lacks.
func missingSections(file, readme string, sections []string) []string {
	var out []string

	for _, s := range sections {
		begin, end := "<!-- BEGIN "+s+" -->", "<!-- END "+s+" -->"
		if !strings.Contains(readme, begin) || !strings.Contains(readme, end) {
			out = append(out, fmt.Sprintf("%s: no %s section; add %s and %s where it goes",
				file, s, begin, end))
		}
	}

	return out
}
