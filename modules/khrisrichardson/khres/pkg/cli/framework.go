// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"
	"slices"
	"strings"
)

// Command-line frameworks: three whose subcommands a module binds, and plain
// flag-based CLIs, which have none.
const (
	Cobra   = "cobra"
	Kingpin = "kingpin"
	Kong    = "kong"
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
	Kong: {"github.com/alecthomas/kong"},
}

// FrameworkOf returns the framework a CLI's own import paths, imports, name:
// cobra, kingpin or kong, or flag when they name none. It fails when they name
// more than one, since imports cannot then say which one reads the commands.
func FrameworkOf(imports []string) (string, error) {
	var found []string

	for _, framework := range []string{Cobra, Kingpin, Kong} {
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

	return "", fmt.Errorf("its packages import both %s", strings.Join(found, " and "))
}
