// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	outsideDir   = "cmd/x"
	outsideEntry = outsideDir + "/internal/dagger/entrypoint"
	// ownTaken and listTaken are what the Go SDK writes for the module's own
	// directory and for the files it is built from outside it.
	ownTaken = `      .withDirectory(workspace.cwd, workspace.directory(".", exclude: ["**/.git"]))
`
	listTaken = `      .withDirectory(workspace.cwd + "/../..", workspace.directory("../..",
        include: ["pkg/a/*.go", "pkg/a/[a-z].txt", "pkg/go.mod"],
        exclude: ["**/.git", "**/*_test.go"],
      ))
`
	replacing = "module x\n\nreplace example.com/pkg => ../../pkg\n"
)

// A Go module is built from the files its entrypoint takes from outside it; one
// that replaces nothing and takes nothing passes, with nothing outside it. One
// with replaces whose entrypoint predates them, or that has none yet, is built
// from the whole of each directory. Another SDK's module is not Go's to say.
func TestOutside(t *testing.T) {
	const mod, main = outsideDir + "/go.mod", outsideEntry + "/" + entrypointFile

	whole := []string{"pkg/**"}

	for name, tc := range map[string]struct {
		source tree.Files
		want   []string
	}{
		"listed": {
			tree.Files{mod: replacing, main: listTaken + ownTaken},
			[]string{"pkg/a/*.go", "pkg/a/[a-z].txt", "pkg/go.mod"},
		},
		"nothing outside":    {tree.Files{mod: "module x\n", main: ownTaken}, nil},
		"before its replace": {tree.Files{mod: replacing, main: ownTaken}, whole},
		"not generated yet":  {tree.Files{mod: replacing}, whole},
		"not Go":             {tree.Files{main: "type Entrypoint {}\n"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := outside(t.Context(), tc.source, outsideDir, outsideEntry)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(got, tc.want) {
				t.Errorf("outside = %q, want %q", got, tc.want)
			}
		})
	}

	got, err := outside(t.Context(), tree.Files{mod: replacing}, outsideDir, "")
	if err != nil || !slices.Equal(got, whole) {
		t.Errorf("outside with no entrypoint = %q, %v, want %q", got, err, whole)
	}
}

// An entrypoint in a form other than the SDK's fails, whichever part changed,
// so a change of the form is not read as nothing outside the module.
func TestOutsideRefuses(t *testing.T) {
	for name, contents := range map[string]string{
		"empty":            "",
		"own not taken":    listTaken,
		"no list":          `workspace.directory("../..", exclude: [])` + ownTaken,
		"empty list":       `workspace.directory("../..", include: [])` + ownTaken,
		"list not strings": `workspace.directory("../..", include: files)` + ownTaken,
		"path not literal": `workspace.directory(root, include: ["a"])` + ownTaken,
		"beyond the root":  `workspace.directory("../../..", include: ["a"])` + ownTaken,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := outside(t.Context(), tree.Files{
				outsideDir + "/go.mod": replacing, outsideEntry + "/" + entrypointFile: contents,
			}, outsideDir, outsideEntry)
			if err == nil {
				t.Errorf("outside = %q, want an error", got)
			}
		})
	}
}
