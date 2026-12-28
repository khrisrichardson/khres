// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// The import paths of the frameworks.
const (
	cobraImport   = "github.com/spf13/cobra"
	kingpinImport = "github.com/alecthomas/kingpin/v2"
	kongImport    = "github.com/alecthomas/kong"
)

func TestFrameworkOf(t *testing.T) {
	for _, tc := range []struct {
		imports []string
		want    string
	}{
		{[]string{"fmt", cobraImport, "github.com/spf13/pflag"}, cli.Cobra},
		{[]string{kingpinImport}, cli.Kingpin},
		{[]string{"gopkg.in/alecthomas/kingpin.v2"}, cli.Kingpin},
		{[]string{kongImport, "os"}, cli.Kong},
		{[]string{"flag", "os"}, cli.Flag},
		{nil, cli.Flag},
		// A package under cobra's path is not cobra itself.
		{[]string{"github.com/spf13/cobra/doc"}, cli.Flag},
	} {
		got, err := cli.FrameworkOf(tc.imports)
		if err != nil || got != tc.want {
			t.Errorf("FrameworkOf(%q) = %q, %v; want %q", tc.imports, got, err, tc.want)
		}
	}

	for _, several := range [][]string{
		{cobraImport, kingpinImport},
		{cobraImport, kongImport},
		{kongImport, kingpinImport, cobraImport},
	} {
		if got, err := cli.FrameworkOf(several); err == nil {
			t.Errorf("FrameworkOf(%q) = %q; want an error", several, got)
		}
	}
}
