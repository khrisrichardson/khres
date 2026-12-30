// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requirements

import (
	"fmt"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// TestRead checks which requirements are direct, which are replaced, and that a module
// path keeps its case.
func TestRead(t *testing.T) {
	const file, mod = "a/go.mod", `module example.com/a

go 1.27.5

require (
	example.com/local v0.0.0
	example.com/other v1.0.0
	github.com/Example/Tool/v2 v2.1.0
)

require example.com/indirect v1.0.0 // indirect

replace example.com/local => ../local

replace example.com/other v0.9.0 => example.com/fork v1.0.0
`

	all, err := Read(t.Context(), tree.Files{
		file: mod, "a/vendor/b/go.mod": mod, "go.mod": "module example.com\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	got := make([]string, len(all))
	for i := range all {
		got[i] = fmt.Sprintf("%s:%d %s %s %s %t", all[i].File, all[i].Line, all[i].Module,
			all[i].Purl, all[i].Version, all[i].Replaced)
	}

	if want := []string{
		"a/go.mod:6 example.com/local pkg:golang/example.com/local v0.0.0 true",
		"a/go.mod:7 example.com/other pkg:golang/example.com/other v1.0.0 false",
		"a/go.mod:8 github.com/Example/Tool/v2 pkg:golang/github.com/example/tool/v2 v2.1.0 false",
	}; !slices.Equal(got, want) {
		t.Errorf("Read = %q; want %q", got, want)
	}

	pins, err := Pins(t.Context(), tree.Files{file: mod})
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, len(pins))
	for i := range pins {
		names[i] = pins[i].Symbol
	}

	// A rule may name an indirect one, and none that is read from a directory.
	if want := []string{
		"example.com/other", "github.com/Example/Tool/v2", "example.com/indirect",
	}; !slices.Equal(names, want) {
		t.Errorf("Pins = %q; want %q", names, want)
	}

	every, err := All(t.Context(), tree.Files{file: mod})
	if err != nil {
		t.Fatal(err)
	}

	for i := range every {
		if want := every[i].Module == "example.com/indirect"; every[i].Indirect != want {
			t.Errorf("%s: Indirect = %t; want %t", every[i].Module, every[i].Indirect, want)
		}
	}

	if _, err := Read(t.Context(), tree.Files{"go.mod": "module a\nrequire b\n"}); err == nil {
		t.Error("a go.mod that does not parse was read")
	}
}
