// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toolchain

import (
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/toolchains/golang/go/pkg/golist"
)

// Command-line frameworks: two whose subcommands a module binds, and plain
// flag-based CLIs, which have none.
const (
	Cobra   = "cobra"
	Kingpin = "kingpin"
	Flag    = "flag"
)

// frameworkImports are the import paths of each framework with subcommands.
var frameworkImports = map[string][]string{
	Cobra: {"github.com/spf13/cobra"},
	Kingpin: {
		"github.com/alecthomas/kingpin/v2",
		"github.com/alecthomas/kingpin",
		"gopkg.in/alecthomas/kingpin.v2",
	},
}

// FrameworkOf returns the framework a CLI's own import paths, imports, name:
// cobra or kingpin, or flag when they name neither. It fails when they name
// both, since imports cannot then say which one reads the commands.
func FrameworkOf(imports []string) (string, error) {
	var found []string

	for _, framework := range []string{Cobra, Kingpin} {
		if slices.ContainsFunc(frameworkImports[framework], func(p string) bool {
			return slices.Contains(imports, p)
		}) {
			found = append(found, framework)
		}
	}

	switch len(found) {
	case 0:
		return Flag, nil
	case 1:
		return found[0], nil
	}

	return "", fmt.Errorf("its packages import both %s and %s", found[0], found[1])
}

// FrameworkOfList returns the framework a CLI reads its commands with, from
// the output of go list -deps -json for its main package: what its own
// packages import, as golist.OwnImports reads them, named by FrameworkOf. A
// library the CLI uses does not make its imports the CLI's own.
func FrameworkOfList(listJSON string) (string, error) {
	imports, err := golist.OwnImports(listJSON)
	if err != nil {
		return "", err
	}

	return FrameworkOf(imports)
}
