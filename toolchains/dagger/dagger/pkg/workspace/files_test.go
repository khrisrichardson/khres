// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"
)

// A module's own outputs are named in its directory, which InDir gives them,
// and are the only files its module writers write.
func TestInModule(t *testing.T) {
	lock := Files{Writes: []Output{{
		Kind: Exclusive, InModule: true, Paths: []string{"package.json", "package-lock.json"},
	}}}
	if !lock.writesInModule("package-lock.json") || lock.writesInModule("main.go") {
		t.Error("writesInModule does not follow the declared outputs")
	}

	placed := lock.InDir("toolchains/npm/cli/cmd/npm")

	want := []string{
		"toolchains/npm/cli/cmd/npm/package.json", "toolchains/npm/cli/cmd/npm/package-lock.json",
	}
	if o := placed.Writes[0]; o.InModule || !slices.Equal(o.Paths, want) {
		t.Errorf("InDir = %+v, want %v", o, want)
	}

	if lock.Writes[0].Paths[0] != "package.json" {
		t.Error("InDir changed the Files it was given")
	}
}

// Directories of the layout TestGoPackagesBelow lays out.
const (
	tool = "t/cmd/tool"
	uPkg = "u/pkg"
)

// A module with no Dagger module below it reads every Go file below it; one
// that holds one reads its other packages' Go files and its other modules'
// go.mod and go.sum, by directory, and only the embedded files outside the
// Dagger module.
func TestGoPackagesBelow(t *testing.T) {
	embedded := []string{"a/static", "a/static/**", "other/x"}
	got := GoPackagesBelow([]string{"a", "lib"}, embedded, GoLayout{})

	want := []string{
		"a/**/*.go", "a/**/go.mod", "a/**/go.sum", "a/static", "a/static/**",
		"lib/**/*.go", "lib/**/go.mod", "lib/**/go.sum",
	}
	if !slices.Equal(got, want) {
		t.Errorf("GoPackagesBelow = %v, want %v", got, want)
	}

	got = GoPackagesBelow([]string{"."}, nil, GoLayout{})
	if !slices.Equal(got, []string{GoSources, GoMods, GoSums}) {
		t.Errorf("GoPackagesBelow(.) = %v", got)
	}

	layout := GoLayout{
		Modules:       []string{"t", tool, "t/cmd/transform", "u/cmd/u", uPkg},
		DaggerModules: []string{tool, "u/cmd/u"},
		Packages: []string{
			"t", "t/api/v1", tool, "t/cmd/tool/internal", "t/cmd/transform", uPkg,
		},
	}
	embedded = []string{"t/cmd/transform/x.yaml", "t/cmd/tool/y.yaml"}
	got = GoPackagesBelow([]string{"t", uPkg}, embedded, layout)

	want = []string{
		"t/*.go", "t/api/v1/*.go", "t/cmd/transform/*.go", "t/cmd/transform/go.mod",
		"t/cmd/transform/go.sum", "t/cmd/transform/x.yaml", "t/go.mod", "t/go.sum",
		"u/pkg/**/*.go", "u/pkg/**/go.mod", "u/pkg/**/go.sum",
	}
	if !slices.Equal(got, want) {
		t.Errorf("GoPackagesBelow with a Dagger module below = %v, want %v", got, want)
	}
}
