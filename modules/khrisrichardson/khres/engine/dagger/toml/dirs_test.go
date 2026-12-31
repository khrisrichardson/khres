// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toml_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The module directories are the workspace's own, sorted, and a workspace with
// no dagger.toml has none.
func TestModuleDirs(t *testing.T) {
	source := tree.Files{model.Config: `
[modules.tool]
source = "modules/o/r/cmd/tool/"

[modules.mod]
source = ".dagger/modules/mod"

[modules.go-sdk]
source = "github.com/dagger/go-sdk@v1.0.0"
`}

	want := []string{modDir, toolDir}

	got, err := toml.ModuleDirs(t.Context(), source)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ModuleDirs = %q, %v; want %q", got, err, want)
	}

	got, err = toml.ModuleDirs(t.Context(), tree.Files{})
	if err != nil || got != nil {
		t.Errorf("ModuleDirs of no dagger.toml = %q, %v; want none", got, err)
	}
}

// A module is another SDK's when its manifest names another runtime or dagger.toml has it
// in another SDK's scope, and not when it says neither or its scope only has clients.
func TestModulesOfOthers(t *testing.T) {
	const manifest = "/dagger-module.toml"

	source := tree.Files{
		model.Config: `
[sdks.go.scopes."./m/address"]
is-module = true

[sdks.go.scopes."m/go"]
is-module = true

[sdks.python.scopes."./m/python"]
is-module = true
name = "python"

[sdks.python.scopes."m/new"]
clients = ["./m/go"]
`,
		"m/address" + manifest: "name = \"address\"\n\n[runtime]\nsource = \"example.com/go-sdk@v1\"\n",
		"m/dang" + manifest:    "name = \"dang\"\n\n[runtime]\nsource = \"dang\"\n",
		"m/go" + manifest:      "name = \"go\"\n\n[entrypoint]\nkind = \"dang\"\n",
		"m/new" + manifest:     "name = \"new\"\n",
		"m/python" + manifest:  "name = \"python\"\n\n[runtime]\nsource = \"python\"\n",
		"m/runtime" + manifest: "name = \"runtime\"\n\n[runtime]\nsource = \"go\"\n",
	}

	want := []string{"m/dang", "m/python"}

	got, err := toml.ModulesOfOthers(t.Context(), source, "go")
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ModulesOfOthers = %q, %v; want %q", got, err, want)
	}

	// With no scope to say whose it is, a runtime under any other name is another's.
	delete(source, model.Config)

	want = []string{"m/address", "m/dang", "m/python"}

	got, err = toml.ModulesOfOthers(t.Context(), source, "go")
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ModulesOfOthers of no dagger.toml = %q, %v; want %q", got, err, want)
	}

	for _, file := range []string{model.Config, "m/new" + manifest} {
		if _, err := toml.ModulesOfOthers(t.Context(), tree.Files{file: "name = "}, "go"); err == nil {
			t.Errorf("ModulesOfOthers read a %s that is no TOML", file)
		}
	}
}
