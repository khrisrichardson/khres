// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package golist_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
)

// Only the CLI's own packages count, those of the main module and of a module
// replaced by a directory: cobra imported by a dependency, or by a module
// replaced by another at a version, does not.
func TestOwnImports(t *testing.T) {
	const list = `{"ImportPath": "github.com/spf13/cobra",
	"Module": {"Path": "github.com/spf13/cobra"},
	"Imports": ["github.com/spf13/pflag"]}
{"ImportPath": "flag", "Imports": ["errors"]}
{"ImportPath": "example.com/lib",
	"Module": {"Path": "example.com/lib"},
	"Imports": ["github.com/spf13/cobra"]}
{"ImportPath": "example.com/fork",
	"Module": {"Path": "example.com/fork",
		"Replace": {"Path": "example.org/fork", "Version": "v1.0.0"}},
	"Imports": ["github.com/spf13/cobra"]}
{"ImportPath": "example.com/cli/client/cmd",
	"Module": {"Path": "example.com/cli/client",
		"Replace": {"Path": "./client", "Dir": "/src/client"}},
	"Imports": ["os"]}
{"ImportPath": "example.com/cli",
	"Module": {"Path": "example.com/cli", "Main": true},
	"Imports": ["example.com/lib", "flag"]}
`

	got, err := golist.OwnImports(list)
	if err != nil || !slices.Equal(got, []string{"os", "example.com/lib", "flag"}) {
		t.Errorf("OwnImports = %q, %v; want the CLI's own imports only", got, err)
	}

	if _, err := golist.OwnImports("{"); err == nil {
		t.Error("OwnImports of a truncated object: want an error")
	}
}

// A command's own packages are those of the main module and of a module
// replaced by a directory, each once, a test variant as the package it varies;
// a dependency's package, a test's generated main and an external test package
// are left out.
func TestOwnPackages(t *testing.T) {
	const list = `{"ImportPath": "example.com/lib", "Name": "lib",
	"Module": {"Path": "example.com/lib"}}
{"ImportPath": "example.com/cli/client/cmd", "Name": "cmd",
	"Module": {"Path": "example.com/cli/client",
		"Replace": {"Path": "./client", "Dir": "/src/client"}}}
{"ImportPath": "example.com/cli", "Name": "main",
	"Module": {"Path": "example.com/cli", "Main": true}}
{"ImportPath": "example.com/cli [example.com/cli.test]", "Name": "main",
	"Module": {"Path": "example.com/cli", "Main": true}}
{"ImportPath": "example.com/cli_test [example.com/cli.test]", "Name": "main_test",
	"Module": {"Path": "example.com/cli", "Main": true}}
{"ImportPath": "example.com/cli.test", "Name": "main",
	"Module": {"Path": "example.com/cli", "Main": true}}
`

	got, err := golist.OwnPackages(list)
	if err != nil {
		t.Fatal(err)
	}

	want := []golist.Package{
		{ImportPath: "example.com/cli/client/cmd", Module: "example.com/cli/client"},
		{ImportPath: "example.com/cli", Module: "example.com/cli"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("OwnPackages = %v, want %v", got, want)
	}

	if _, err := golist.OwnPackages("{"); err == nil {
		t.Error("OwnPackages of a truncated object: want an error")
	}
}

// A main module's package reaches a prefix through any package it depends on,
// or by lying under it, as a test variant reaches what its test imports; a
// package of another module is not answered, and a path that only shares a
// prefix's first letters does not match.
func TestReaches(t *testing.T) {
	const list = `{"ImportPath": "dagger.io/dagger",
	"Module": {"Path": "dagger.io/dagger"}}
{"ImportPath": "example.com/m/plain",
	"Module": {"Path": "example.com/m", "Main": true},
	"Deps": ["daggerish/x", "strings"]}
{"ImportPath": "example.com/m/client",
	"Module": {"Path": "example.com/m", "Main": true},
	"Deps": ["dagger.io/dagger", "strings"]}
{"ImportPath": "example.com/m/plain [example.com/m/plain.test]",
	"Module": {"Path": "example.com/m", "Main": true},
	"Deps": ["dagger.io/dagger", "example.com/m/client"]}
`

	got, err := golist.Reaches(list, "dagger.io", "dagger")
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{
		"example.com/m/plain":                            false,
		"example.com/m/client":                           true,
		"example.com/m/plain [example.com/m/plain.test]": true,
	}
	if !maps.Equal(got, want) {
		t.Errorf("Reaches = %v, want %v", got, want)
	}

	if _, err := golist.Reaches("{", "dagger"); err == nil {
		t.Error("Reaches of a truncated object: want an error")
	}
}
