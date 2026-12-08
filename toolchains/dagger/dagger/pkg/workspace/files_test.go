// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"
)

// A module's own outputs are named in its directory, which InDir gives them,
// and are the only files its module writers write.
func TestInModule(t *testing.T) {
	lock := Files{Writes: []Output{{
		Kind: Exclusive, InModule: true, Paths: []string{"package.json", "package-lock.json"},
	}}}
	if !lock.writesInModule("package-lock.json") || lock.writesInModule("main.go") {
		t.Error("writesInModule does not follow the declared outputs")
	}
	placed := lock.InDir("toolchains/npm/cli/cmd/npm")
	want := []string{
		"toolchains/npm/cli/cmd/npm/package.json", "toolchains/npm/cli/cmd/npm/package-lock.json",
	}
	if o := placed.Writes[0]; o.InModule || !slices.Equal(o.Paths, want) {
		t.Errorf("InDir = %+v, want %v", o, want)
	}
	if lock.Writes[0].Paths[0] != "package.json" {
		t.Error("InDir changed the Files it was given")
	}
}
