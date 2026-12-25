// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package steps says which go commands build a Go command from source, for
// whatever runs them. What runs them in different places from one definition
// builds the same binary.
package steps

import (
	"maps"
	"slices"
)

// Build is a build of one Go command.
type Build struct {
	// Package is the main package, relative to the directory of its go.mod.
	Package string
	// Floors is the version to raise a Go module the build uses to, by module
	// path. go get sets each version as given, so one below what the build uses
	// lowers it.
	Floors map[string]string
	// Symbols keeps the binary's symbol table and debug information, which the
	// build otherwise drops.
	Symbols bool
}

// Commands returns what builds b in its module's directory and writes the
// binary to output: one go get of every floor, so that go settles them
// together, when it has any, then go build. That go get names the package too.
// Of the floors alone, it would leave out of go.sum the sum of the go.mod of a
// module that a raised one newly needs, which go build then fails on.
//
// The build trims the paths of the source, the module cache and the toolchain,
// so the binary does not depend on where it was built.
func (b *Build) Commands(output string) [][]string {
	build := []string{"go", "build", "-trimpath", "-o", output}
	if !b.Symbols {
		build = append(build, "-ldflags=-s")
	}

	build = append(build, b.Package)
	if len(b.Floors) == 0 {
		return [][]string{build}
	}

	get := []string{"go", "get"}
	for _, module := range slices.Sorted(maps.Keys(b.Floors)) {
		get = append(get, module+"@"+b.Floors[module])
	}

	return [][]string{append(get, b.Package), build}
}
