// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// TestChanges checks that each line apidiff prints is a change of the module,
// that nothing printed is none, and that a line of another form fails.
func TestChanges(t *testing.T) {
	const module = "example.com/tool/pkg"

	for _, c := range []struct {
		name    string
		printed string
		want    []string
		fails   bool
	}{
		{"nothing", "", nil, false},
		{
			"an identifier and a package",
			"- ./cli.(*Record).Source: removed\n- package example.com/tool/pkg/sources: removed\n",
			[]string{
				module + ": ./cli.(*Record).Source: removed",
				module + ": package example.com/tool/pkg/sources: removed",
			},
			false,
		},
		{"another form", "Incompatible changes:\n- ./cli.Run: removed\n", nil, true},
	} {
		got, err := changes(module, c.printed)
		if (err != nil) != c.fails {
			t.Errorf("%s: changes() fails with %v, want a failure %v", c.name, err, c.fails)
		}

		said := make([]string, 0, len(got))
		for _, g := range got {
			said = append(said, g.String())
		}

		if !slices.Equal(said, c.want) {
			t.Errorf("%s: changes() = %q, want %q", c.name, said, c.want)
		}
	}
}
