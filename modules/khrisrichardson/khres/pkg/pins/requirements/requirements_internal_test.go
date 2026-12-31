// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requirements

import (
	"fmt"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// root is the go.mod at the root of a workspace.
const root = "go.mod"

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
		file: mod, "a/vendor/b/go.mod": mod, root: "module example.com\n",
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

	if _, err := Read(t.Context(), tree.Files{root: "module a\nrequire b\n"}); err == nil {
		t.Error("a go.mod that does not parse was read")
	}
}

// A replace directive that names the version required goes before one for every version,
// whichever comes first, as in Go.
func TestReplacement(t *testing.T) {
	const (
		requires = "module example.com/a\n\nrequire example.com/b v1.0.0\n\n"
		every    = "replace example.com/b => ../b\n"
		one      = "replace example.com/b v1.0.0 => example.com/b v1.2.0\n"
	)

	for name, c := range map[string]struct {
		replaces string
		want     Replacement
	}{
		"none":          {"", Replacement{}},
		"every version": {every, Replacement{Module: "../b", Line: 5}},
		"every, then one": {
			every + one, Replacement{Module: "example.com/b", Version: "v1.2.0", Line: 6},
		},
		"one, then every": {
			one + every, Replacement{Module: "example.com/b", Version: "v1.2.0", Line: 5},
		},
	} {
		all, err := All(t.Context(), tree.Files{root: requires + c.replaces})
		if err != nil {
			t.Fatal(err)
		}

		if got := all[0]; got.By != c.want || got.Replaced != (c.replaces != "") {
			t.Errorf("%s: read from %+v, replaced %t; want %+v", name, got.By, got.Replaced, c.want)
		}
	}
}
