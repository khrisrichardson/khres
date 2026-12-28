// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package model_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// Only the statements that set an owned key are left out of the text compared,
// whatever their values hold, and every other line stays, with its table.
func TestTOMLKeysRemainder(t *testing.T) {
	const kept = "m\tother = 1\nm\tlast = 2\n"

	for name, tt := range map[string]struct {
		contents, want string
	}{
		"a bracket in a literal string": {"[m]\nname = 'a[b'\nother = 1\nlast = 2\n", kept},
		"a bracket after an escaped quote": {
			`[m]` + "\n" + `name = "a\"[b"` + "\nother = 1\nlast = 2\n", kept,
		},
		"a header in an owned multi-line string": {
			"[m]\nname = \"\"\"\n[x]\n\"\"\"\nother = 1\nlast = 2\n", kept,
		},
		"a header in another multi-line string": {
			"[m]\ntext = \"\"\"\n[x]\n\"\"\"\nother = 1\n",
			"m\ttext = \"\"\"\nm\t[x]\nm\t\"\"\"\nm\tother = 1\n",
		},
		"an owned array": {
			"[m]\nname = [ # why\n  \"]\", # not the end\n]\nother = 1\nlast = 2\n", kept,
		},
		"a quoted key":   {"[m]\n'name' = 1\nother = 1\nlast = 2\n", kept},
		"a dotted key":   {"m.name = 1\nm.other = 1\n", "\tm.other = 1\n"},
		"an equals sign": {"[m]\n\"a=b\" = 1\n", "m\t\"a=b\" = 1\n"},
		"comments": {
			"# file\n\n# of m\n[m] # header\n# above\nname = 1 # why\n# below\n\n" +
				"# of x\n[x]\n  a = 1 # why\n# end",
			"\t# file\nm\t# of m\n" + "m\t# header\n" + "m\t# above\n" + "m\t# below\n" +
				"x\t# of x\n" + "x\ta = 1 # why\n" + "x\t# end\n",
		},
		"a comment after a header": {
			"[m]# header\nname = 1\n[[x]] # each\n[[x]]\n[\"a # b\"]\nc = 1\n[m.sub]\t# last",
			"m\t# header\nx\t# each\na # b\tc = 1\nm.sub\t# last\n",
		},
		"a comment after a header, with carriage returns": {
			"[m] # header\r\nname = 1\r\n", "m\t# header\n",
		},
		"carriage returns": {"[m]\r\nname = 1\r\nother = 1\r\nlast = 2\r\n", kept},
	} {
		got, err := model.TOMLKeys("m.name").Mask(tt.contents)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if got.Text != tt.want {
			t.Errorf("%s: text = %q, want %q", name, got.Text, tt.want)
		}
	}
}
