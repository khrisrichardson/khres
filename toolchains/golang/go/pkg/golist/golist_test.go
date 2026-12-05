// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package golist

import (
	"slices"
	"testing"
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
	got, err := OwnImports(list)
	if err != nil || !slices.Equal(got, []string{"os", "example.com/lib", "flag"}) {
		t.Errorf("OwnImports = %q, %v; want the CLI's own imports only", got, err)
	}
	if _, err := OwnImports("{"); err == nil {
		t.Error("OwnImports of a truncated object: want an error")
	}
}
