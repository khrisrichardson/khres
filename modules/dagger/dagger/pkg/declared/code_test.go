// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"slices"
	"testing"
)

// A module's code is its own Go source and manifests, the files it embeds,
// and what its manifest includes, joined to the workspace's root.
func TestCode(t *testing.T) {
	includes, err := Included(xDir, `name = "x"
include = ["../../pkg/a/*.go", "../../pkg/go.mod", "!../../**/*_test.go", "**/*_test.go"]
`)
	if err != nil {
		t.Fatal(err)
	}

	embedded := []string{"cmd/x/env.yaml", "cmd/xy/env.yaml", "cmd/env.yaml"}
	got := modulePatterns(xDir, includes, embedded)

	want := []string{
		"cmd/x/**/*.go", "cmd/x/**/go.mod", "cmd/x/**/go.sum", "cmd/x/**/dagger-module.toml",
		"cmd/x/env.yaml", "pkg/a/*.go", "pkg/go.mod", "cmd/x/**/*_test.go",
	}
	if !slices.Equal(got, want) {
		t.Errorf("modulePatterns = %q, want %q", got, want)
	}
}

// A manifest may include nothing outside the workspace.
func TestIncludedRefuses(t *testing.T) {
	if _, err := Included(xDir, `include = ["../../../a"]`); err == nil {
		t.Error("included took a file outside the workspace")
	}

	if _, err := Included(xDir, `include = [`); err == nil {
		t.Error("included parsed a malformed manifest")
	}
}

// A module's entrypoint is where its manifest says, and a module with none
// names none; a malformed manifest fails.
func TestEntrypoint(t *testing.T) {
	got, err := entrypoint(xDir, `name = "x"

[entrypoint]
kind = "dang"
source = "./internal/dagger/entrypoint"
`)
	if err != nil {
		t.Fatal(err)
	}

	if want := "cmd/x/internal/dagger/entrypoint/**"; got != want {
		t.Errorf("entrypoint = %q, want %q", got, want)
	}

	if got, err := entrypoint(xDir, `name = "x"`); err != nil || got != "" {
		t.Errorf("entrypoint of none = %q, %v", got, err)
	}

	if _, err := entrypoint(xDir, `[entrypoint`); err == nil {
		t.Error("entrypoint parsed a malformed manifest")
	}
}
