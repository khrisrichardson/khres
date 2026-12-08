// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package members

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

func TestReached(t *testing.T) {
	const lib = "lib"
	replaces := map[string][]string{
		"a": {lib, "b"},
		"b": {lib},
		lib: {"base"},
		"c": nil,
	}
	if got, want := reached("a", replaces), []string{"a", "b", "base", lib}; !slices.Equal(got, want) {
		t.Errorf("reached(a) = %v, want %v", got, want)
	}
	if got, want := reached("c", replaces), []string{"c"}; !slices.Equal(got, want) {
		t.Errorf("reached(c) = %v, want %v", got, want)
	}
	cyclic := map[string][]string{"x": {"y"}, "y": {"x"}}
	if got, want := reached("x", cyclic), []string{"x", "y"}; !slices.Equal(got, want) {
		t.Errorf("reached(x) = %v, want %v", got, want)
	}
}

func TestGoPackagePatterns(t *testing.T) {
	got := goPackagePatterns([]string{"a", "lib"}, []string{"a/static", "a/static/**", "other/x"})
	want := []string{
		"a/**/*.go", "a/**/go.mod", "a/**/go.sum", "a/static", "a/static/**",
		"lib/**/*.go", "lib/**/go.mod", "lib/**/go.sum",
	}
	if !slices.Equal(got, want) {
		t.Errorf("goPackagePatterns = %v, want %v", got, want)
	}
	got = goPackagePatterns([]string{"."}, nil)
	if !slices.Equal(got, []string{workspace.GoSources, workspace.GoMods, workspace.GoSums}) {
		t.Errorf("goPackagePatterns(.) = %v", got)
	}
}

func TestLocalReplaces(t *testing.T) {
	got, err := localReplaces("tools/a/go.mod",
		"module a\n\ngo 1.26\n\nreplace (\n\tlib => ../../lib\n\tx => example.com/x v1.0.0\n)\n")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"lib"}) {
		t.Errorf("localReplaces = %v, want [lib]", got)
	}
}
