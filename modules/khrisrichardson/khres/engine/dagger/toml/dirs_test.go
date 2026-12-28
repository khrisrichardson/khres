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
