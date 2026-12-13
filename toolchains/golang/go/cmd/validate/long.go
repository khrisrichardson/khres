// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"dagger/go-validate/internal/dagger"
)

// shortMarker is the call a test makes to skip itself under -short.
const shortMarker = "testing.Short()"

// longPackages returns, as ./-relative patterns, the packages of the Go module
// in dir whose tests call testing.Short: those with a long test.
func longPackages(ctx context.Context, dir *dagger.Directory) ([]string, error) {
	tests, err := dir.Glob(ctx, "**/*_test.go")
	if err != nil {
		return nil, err
	}

	mods, err := dir.Glob(ctx, "**/go.mod")
	if err != nil {
		return nil, err
	}

	marked := map[string]bool{}

	for _, t := range tests {
		contents, err := dir.File(t).Contents(ctx)
		if err != nil {
			return nil, err
		}

		marked[t] = strings.Contains(contents, shortMarker)
	}

	return long(marked, mods), nil
}

// long returns, sorted and ./-relative, the package of each test file marked
// true, leaving out those in testdata and those of a module nested in this
// one, which mods, the go.mod files under its directory, name.
func long(marked map[string]bool, mods []string) []string {
	nested := map[string]bool{}

	for _, m := range mods {
		if d := path.Dir(m); d != "." {
			nested[d] = true
		}
	}

	pkgs := map[string]bool{}

	for file, ok := range marked {
		if pkg := path.Dir(file); ok && own(pkg, nested) {
			pkgs[pattern(pkg)] = true
		}
	}

	return slices.Sorted(maps.Keys(pkgs))
}

// pattern returns pkg, a directory relative to the module's, as go test takes
// it: ./ before it, or . for the module's own directory.
func pattern(pkg string) string {
	if pkg == "." {
		return pkg
	}

	return "./" + pkg
}

// own reports whether pkg is a package of the module: in no testdata
// directory, and in no directory of nested.
func own(pkg string, nested map[string]bool) bool {
	for d := pkg; d != "."; d = path.Dir(d) {
		if nested[d] || path.Base(d) == "testdata" {
			return false
		}
	}

	return true
}
