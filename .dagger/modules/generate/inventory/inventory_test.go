// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package inventory_test

import (
	"strings"
	"testing"

	"dagger/generate/inventory"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks/host"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The files of TestEdits's workspaces.
const (
	config = "dagger.toml"
	env    = "a/env.yaml"
)

// pin is a marked pin, as an env.yaml holds one.
const pin = "GIT: 2.52.0-r0 # pin: pkg:apk/wolfi/git # kpt-set: " +
	"${https://packages.wolfi.dev/os?name=git}\n"

// Edits writes one file, the bill of materials, which holds each marked pin.
func TestEdits(t *testing.T) {
	edits, err := inventory.Edits(t.Context(), tree.Files{config: "", env: pin})
	if err != nil {
		t.Fatal(err)
	}

	if len(edits) != 1 || edits[0].Path != "pins.json" || edits[0].Removed ||
		!strings.Contains(edits[0].Contents, `"pkg:apk/wolfi/git@2.52.0-r0`) {
		t.Errorf("Edits = %v, want pins.json written with git's pin", edits)
	}
}

// Edits fails with no dagger.toml, on one it cannot read, and on a pin with no
// marker, which the bill would leave out.
func TestEditsFails(t *testing.T) {
	for name, files := range map[string]tree.Files{
		"no dagger.toml":  {env: pin},
		"bad dagger.toml": {config: "=", env: pin},
		"a pin with no marker": {
			config: "",
			env:    "GIT: 2.52.0-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
		},
	} {
		if edits, err := inventory.Edits(t.Context(), files); err == nil {
			t.Errorf("%s: Edits = %v, want an error", name, edits)
		}
	}
}

// The generator holds to the rules a reconcile rests on.
func TestGenerator(t *testing.T) {
	err := host.TestGenerator(t.Context(), tree.Files{config: "", env: pin}, nil, inventory.Generator)
	if err != nil {
		t.Error(err)
	}
}
