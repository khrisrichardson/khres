// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/dagger-validate/internal/dagger"
)

// readme is the name of a directory's README.
const readme = "README.md"

// readmesFiles is what Readmes reads: the modules dagger.toml records, what
// each declares, and every README.
var readmesFiles = declaration.Files{
	Inputs:        []string{declaration.Config, "**/" + readme},
	DaggerModules: true,
}

// roleDirectives are the directives a module declares a role with: a check, a
// generator or a service.
var roleDirectives = []string{"check", "generate", "up"}

// Readmes fails when a module's nearest README holds no generated section.
//
// A module that declares a check, a generator or a service is documented in
// the nearest README at or above its directory, and the generators that
// document what a module declares write into a README only between the BEGIN
// and END markers of a section, never anywhere else. A module whose nearest
// README holds no section would go undocumented with nothing failing; give its
// README the markers of the section that lists it, such as
// <!-- BEGIN modules --> and <!-- END modules -->.
// +check
func (*DaggerValidate) Readmes(ctx context.Context, ws *dagger.Workspace) error {
	src := readmesFiles.Source(ws)

	modules, err := modules(ctx, src)
	if err != nil {
		return err
	}

	declaring, err := declaringModules(ctx, readmesFiles.Artifacts(ws))
	if err != nil {
		return err
	}

	found, err := src.Glob(ctx, "**/"+readme)
	if err != nil {
		return err
	}

	sections := map[string]bool{}

	for _, file := range found {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return err
		}

		sections[file] = hasSection(contents)
	}

	var dirs []string

	for _, name := range declaring {
		if dir, ok := modules[name]; ok {
			dirs = append(dirs, dir)
		}
	}

	if missing := undocumented(dirs, sections); len(missing) > 0 {
		return fmt.Errorf("these modules declare a check, a generator or a service, but no README at or "+
			"above them holds a generated section; give the nearest one the BEGIN and END markers of "+
			"the section that lists them:\n%s", strings.Join(missing, "\n"))
	}

	return nil
}

// modules returns the workspace's own modules, by name, with each one's
// directory, as dagger.toml records them.
func modules(ctx context.Context, src *core.Directory) (map[string]string, error) {
	contents, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, err
	}

	return daggertoml.Modules(contents)
}

// declaringModules returns, sorted, the names of the modules that declare a
// role, as the engine reads them: the first segment of each such function's
// path.
func declaringModules(ctx context.Context, artifacts *core.Artifacts) ([]string, error) {
	items, err := artifacts.FilterDirectives(roleDirectives).Items(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the modules' checks, generators and services: %w", err)
	}

	var names []string

	for _, item := range items {
		segments, err := item.Path(ctx)
		if err != nil {
			return nil, err
		}

		if len(segments) > 0 && !slices.Contains(names, segments[0]) {
			names = append(names, segments[0])
		}
	}

	slices.Sort(names)

	return names, nil
}

// sectionBegin finds the name of each generated section a README opens.
var sectionBegin = regexp.MustCompile(`<!-- BEGIN ([a-z]+) -->`)

// hasSection reports whether contents, a README, holds a generated section:
// a BEGIN marker and, after it, the END marker of the same name.
func hasSection(contents string) bool {
	for _, loc := range sectionBegin.FindAllStringSubmatchIndex(contents, -1) {
		name := contents[loc[2]:loc[3]]
		if strings.Contains(contents[loc[1]:], "<!-- END "+name+" -->") {
			return true
		}
	}

	return false
}

// undocumented returns, sorted, each of dirs, a module's directory, whose
// nearest README at or above it, as sections holds whether each README holds a
// generated section, is missing or holds none.
func undocumented(dirs []string, sections map[string]bool) []string {
	var out []string

	for _, dir := range dirs {
		nearest, ok := nearestReadme(dir, sections)

		switch {
		case !ok:
			out = append(out, dir+": no README at or above it")
		case !sections[nearest]:
			out = append(out, dir+": "+nearest+" holds no generated section")
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// nearestReadme returns the README nearest dir, at it or above it, among those
// sections holds.
func nearestReadme(dir string, sections map[string]bool) (string, bool) {
	for d := path.Clean(dir); ; d = path.Dir(d) {
		file := path.Join(d, readme)
		if _, ok := sections[file]; ok {
			return file, true
		}

		if d == "." || d == "/" {
			return "", false
		}
	}
}
