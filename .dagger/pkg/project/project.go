// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package project holds this repository's own layout: one project per upstream
// repository, at modules/<owner>/<repo>, what each holds, and the sections of
// its README.
//
// The modules that write the READMEs and that check them read it here, so they
// agree on what a project can fill. The library modules read none of it: they
// find what they need from dagger.toml and what each module declares.
package project

import (
	"path"
	"slices"
	"strings"
)

// Root is the directory holding the repository's projects.
const Root = "modules"

// GoFiles is the pattern of a project's Go files, from its directory, among
// which Library finds its library's.
const GoFiles = "**/*.go"

// The sections of a project's README that transform/docs fills.
const (
	ModulesSection = "modules"
	LibrarySection = "library"
	RunningSection = "running"
)

// Of returns the name of the project that p is, or is in, such as o/r for
// modules/o/r/cmd/tool, and false for a path in no project.
func Of(p string) (string, bool) {
	parts := strings.Split(path.Clean(p), "/")
	if len(parts) < 3 || parts[0] != Root {
		return "", false
	}

	return parts[1] + "/" + parts[2], true
}

// Dir returns the directory of the project named name, such as modules/o/r for
// o/r.
func Dir(name string) string {
	return path.Join(Root, name)
}

// Dirs returns, sorted, the directory of each project that holds one of paths.
func Dirs(paths []string) []string {
	var out []string

	for _, p := range paths {
		if name, ok := Of(p); ok {
			out = append(out, Dir(name))
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// Modules returns the names of each project's Dagger modules, sorted, by the
// project's directory. dirs holds the directory of each module of the
// workspace, by name.
func Modules(dirs map[string]string) map[string][]string {
	out := map[string][]string{}

	for name, dir := range dirs {
		if project, ok := Of(dir); ok {
			out[Dir(project)] = append(out[Dir(project)], name)
		}
	}

	for _, names := range out {
		slices.Sort(names)
	}

	return out
}

// Library returns the directories of the Go packages of the library of the
// project in dir, sorted, found among files: every package but its commands, in
// cmd, its KRM function's types, in api, and those of tests, of internal
// directories and of testdata. A project keeps its library where it likes, in
// pkg or in a Go module of its own.
func Library(dir string, files []string) []string {
	var dirs []string

	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || slices.ContainsFunc(strings.Split(f, "/"),
			func(part string) bool { return part == "internal" || part == "testdata" }) {
			continue
		}

		top, _, _ := strings.Cut(strings.TrimPrefix(f, dir+"/"), "/")
		if top == "cmd" || top == "api" {
			continue
		}

		dirs = append(dirs, path.Dir(f))
	}

	slices.Sort(dirs)

	return slices.Compact(dirs)
}

// Sections returns the sections a project's README holds: running for a
// project with modules or a KRM function, modules for one with modules, and
// library for one with Go packages others import.
func Sections(modules, function, library bool) []string {
	var out []string
	if modules {
		out = append(out, ModulesSection)
	}

	if library {
		out = append(out, LibrarySection)
	}

	if modules || function {
		out = append(out, RunningSection)
	}

	return out
}
