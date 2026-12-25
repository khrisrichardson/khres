// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// The files of a module that TestEdits's workspaces hold.
const (
	wolfiEnv = wolfiDir + "/env.yaml"
	basePin  = "BASE: latest@sha256:0 # kpt-set: ${" + wolfios.BaseSetter + "}\n"
	aEnv     = "a/env.yaml"
	aGoMod   = "module dagger/a\n"
	aModule  = "name = \"a\"\n"
)

// Edits writes the pins of each Go module, and the lock of each that is a Dagger
// module too and does not provide wolfi-base; from any other it removes one.
func TestEdits(t *testing.T) {
	edits, err := Edits(t.Context(), tree.Files{
		wolfiEnv:                         basePin,
		wolfiDir + "/go.mod":             "module dagger/wolfi\n",
		wolfiDir + "/dagger-module.toml": "name = \"wolfi\"\n",

		"both/env.yaml": gitPin + "\n", "both/go.mod": aGoMod, "both/dagger-module.toml": aModule,
		"library/env.yaml": gitPin + "\n", "library/go.mod": aGoMod,
		"neither/env.yaml": gitPin + "\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := edits.Valid(); err != nil {
		t.Error(err)
	}

	var got []string

	for _, e := range edits {
		if e.Removed {
			got = append(got, "remove "+e.Path)
		} else {
			got = append(got, "write "+e.Path)
		}

		if e.Removed != (e.Contents == "") {
			t.Errorf("%s: removed %t, contents %q", e.Path, e.Removed, e.Contents)
		}
	}

	want := []string{
		"write both/pins.gen.go", "write both/lock.gen.go",
		"write library/pins.gen.go", "remove library/lock.gen.go",
		"write " + wolfiDir + "/pins.gen.go", "remove " + wolfiDir + "/lock.gen.go",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Edits = %q, want %q", got, want)
	}
}

// Edits fails when two modules pin wolfi-base, since either may be the one the
// locks derive from, and on an env.yaml or a manifest it cannot read.
func TestEditsFails(t *testing.T) {
	for name, files := range map[string]tree.Files{
		"two modules pin wolfi-base": {aEnv: basePin, "b/env.yaml": basePin},
		"a setter writes two values": {"a/go.mod": aGoMod, aEnv: gitPin + "\n" +
			"OTHER: 2.53.0-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n"},
		"a manifest names no module": {
			"a/go.mod": aGoMod, aEnv: "", "a/dagger-module.toml": "other = 1\n",
		},
	} {
		if edits, err := Edits(t.Context(), files); err == nil {
			t.Errorf("%s: Edits = %v, want an error", name, edits)
		}
	}
}
