// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

//nolint:gochecknoinits // the tests register the Discovery of embeds once, as its owner would
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: embeds,
		From:     model.YAMLFiles,
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			return source.Matching(ctx, model.YAMLFiles)
		},
	})
}

// withBuiltins registers registered until t ends, in place of what is.
func withBuiltins(t *testing.T, registered map[string]SDK) {
	t.Helper()

	before := builtins
	builtins = registered

	t.Cleanup(func() { builtins = before })
}

// A module's code is what the registered SDK says it is built from in its
// directory, with its manifests, the files a stand-in among those finds in its
// directory, and what its manifest includes, joined to the workspace's root.
func TestCode(t *testing.T) {
	withBuiltins(t, registered)

	const env = "name: env\n"

	source := tree.Files{
		xDir + "/" + manifest: `name = "x"
include = ["../../pkg/a/*.go", "../../pkg/go.mod", "!../../**/*_test.go", "**/*_test.go"]
`,
		xDir + "/main.go":  "package main\n",
		xDir + "/env.yaml": env,
		"cmd/xy/env.yaml":  env,
		"cmd/env.yaml":     env,
	}

	got, err := codeOf(t.Context(), source, []string{xDir})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"cmd/x/**/*.go", "cmd/x/**/go.mod", "cmd/x/**/go.sum", "cmd/x/**/dagger-module.toml",
		"cmd/x/env.yaml", "pkg/a/*.go", "pkg/go.mod", "cmd/x/**/*_test.go",
	}
	if !slices.Equal(got[xDir], want) {
		t.Errorf("codeOf = %q, want %q", got[xDir], want)
	}
}

// What a module is built from may name only stand-ins a package this process
// imports registers.
func TestCodeUnregistered(t *testing.T) {
	const unregistered = "test:unregistered"

	withBuiltins(t, map[string]SDK{"go": {Generator: goSDK, Code: []string{unregistered}}})

	source := tree.Files{xDir + "/" + manifest: `name = "x"`}

	_, err := codeOf(t.Context(), source, []string{xDir})
	if err == nil || !strings.HasPrefix(err.Error(), unregistered+": ") {
		t.Errorf("codeOf = %v, want an error naming %s", err, unregistered)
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
