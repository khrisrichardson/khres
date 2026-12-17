// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli

import "testing"

func TestFrameworkOf(t *testing.T) {
	for _, tc := range []struct {
		imports []string
		want    string
	}{
		{[]string{"fmt", "github.com/spf13/cobra", "github.com/spf13/pflag"}, Cobra},
		{[]string{"github.com/alecthomas/kingpin/v2"}, Kingpin},
		{[]string{"gopkg.in/alecthomas/kingpin.v2"}, Kingpin},
		{[]string{"flag", "os"}, Flag},
		{nil, Flag},
		// A package under cobra's path is not cobra itself.
		{[]string{"github.com/spf13/cobra/doc"}, Flag},
	} {
		got, err := FrameworkOf(tc.imports)
		if err != nil || got != tc.want {
			t.Errorf("FrameworkOf(%q) = %q, %v; want %q", tc.imports, got, err, tc.want)
		}
	}

	both := []string{"github.com/spf13/cobra", "github.com/alecthomas/kingpin/v2"}
	if got, err := FrameworkOf(both); err == nil {
		t.Errorf("FrameworkOf(cobra and kingpin) = %q; want an error", got)
	}
}
