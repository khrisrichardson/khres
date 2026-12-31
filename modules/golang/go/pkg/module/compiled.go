// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"path"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Compiled stands, among the patterns a Files reads, for the files of the workspace's
// Go packages that go build compiles or links beside their Go files, such as assembly
// and C: CompiledFiles finds them. It is optional, as Embeds is: most Go packages have
// none.
const Compiled = "go:compiled"

// CompiledSources are the patterns of the files, other than Go's, that the go command
// builds a package from, by the extensions go/build knows. A file they match is part
// of a package only beside a Go file, so a Files reads Compiled, not these. They are
// for the Within of a Discovery that finds what a package is built from.
var CompiledSources = []string{
	"**/*.c", "**/*.cc", "**/*.cpp", "**/*.cxx", "**/*.m",
	"**/*.h", "**/*.hh", "**/*.hpp", "**/*.hxx",
	"**/*.f", "**/*.F", "**/*.for", "**/*.f90",
	"**/*.s", "**/*.S", "**/*.sx",
	"**/*.swig", "**/*.swigcxx", "**/*.syso",
}

// CompiledFiles returns the files of source that Compiled stands for, sorted: each
// that CompiledSources match in a directory with a Go file. It reads no build
// constraint, so a file for another platform is among them.
func CompiledFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	files, err := source.Matching(ctx, CompiledSources)
	if err != nil || len(files) == 0 {
		return nil, err
	}

	goFiles, err := source.Glob(ctx, GoSources)
	if err != nil {
		return nil, err
	}

	packages := map[string]bool{}
	for _, f := range goFiles {
		packages[path.Dir(f)] = true
	}

	return slices.DeleteFunc(files, func(f string) bool { return !packages[path.Dir(f)] }), nil
}

// compiledPatterns returns the pattern of each file CompiledFiles returns.
func compiledPatterns(ctx context.Context, source tree.Tree) ([]string, error) {
	files, err := CompiledFiles(ctx, source)

	return tree.EachExactly(files), err
}

// Beside returns the patterns of what loading the Go packages of source reads beside
// their Go files, for GoPackagesBelow: the files they embed and those Compiled stands
// for.
func Beside(ctx context.Context, source tree.Tree) ([]string, error) {
	embedded, err := Embedded(ctx, source)
	if err != nil {
		return nil, err
	}

	compiled, err := compiledPatterns(ctx, source)
	if err != nil {
		return nil, err
	}

	return slices.Concat(embedded, compiled), nil
}
