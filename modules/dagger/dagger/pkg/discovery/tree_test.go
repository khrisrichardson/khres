// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

// The engine's discoveries read a tree held in memory as they read Dagger's,
// so they test with no Dagger engine.

// pin is a line of a YAML file that names a setter.
const pin = "A: b # kpt-set: ${c}\n"

// embedded is the file the Go module embeds, which holds a pin, and
// krmignoreContents the .krmignore, which leaves out the directory ignored.
const (
	embedded          = "m/env.yaml"
	krmignoreContents = "ignored\n"
)

// pinsHeld is what a reader of the pins holds of workspaceFiles.
var pinsHeld = map[string]string{krmignore.File: krmignoreContents, embedded: pin}

// embeddedPatterns are the patterns of what the Go module embeds.
var embeddedPatterns = []string{embedded, embedded + "/**", "m/static", "m/static/**"}

// workspaceFiles is the workspace the tests find in: a Go module that embeds
// a file, a shell script by its shebang, and pins, one of them in a directory
// the .krmignore leaves out.
var workspaceFiles = tree.Files{
	"m/go.mod": "module m\n",
	"m/main.go": "package main\n\n//go:embed env.yaml\nvar env string\n\n" +
		"//go:embed all:static\nvar static embed.FS\n",
	embedded:         "name: env\n" + pin,
	"m/run":          "#!/bin/bash\necho run\n",
	"ignored/x.yaml": pin,
	krmignore.File:   krmignoreContents,
}

// Discover finds, for each stand-in it reads, the files its Discovery finds.
func TestDiscover(t *testing.T) {
	reads := []string{
		workspace.GoEmbeds, workspace.GoModuleFiles, workspace.ShellScripts,
		workspace.PinnedFiles, workspace.Attributes,
	}

	got, err := Discover(t.Context(), workspaceFiles, reads)
	if err != nil {
		t.Fatal(err)
	}

	scripts := slices.Sorted(slices.Values(append(slices.Clone(shellExtensions), "m/run")))

	want := map[string][]string{
		workspace.GoEmbeds:      embeddedPatterns,
		workspace.GoModuleFiles: {"m/**"},
		workspace.ShellScripts:  scripts,
		workspace.PinnedFiles:   {krmignore.File, embedded},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Discover = %q, want %q", got, want)
	}
}

// Held holds the .krmignore whole and of each pinned file its pins alone.
func TestHeld(t *testing.T) {
	reads := []string{workspace.PinnedFiles, workspace.GoEmbeds}

	got, err := Held(t.Context(), workspaceFiles, reads)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || !maps.Equal(got[workspace.PinnedFiles], pinsHeld) {
		t.Errorf("Held = %q, want %q", got, pinsHeld)
	}
}

// Resolve puts what each discovery finds in place of its stand-in, finding
// each in the tree for what it reads, and holds the pins by part.
func TestResolve(t *testing.T) {
	var asked [][]string

	source := func(f workspace.Files) tree.Tree {
		asked = append(asked, f.Inputs)

		return workspaceFiles
	}

	reads := []string{workspace.GoEmbeds, workspace.PinnedFiles, workspace.Attributes}

	whole, parts, err := Resolve(t.Context(), workspace.Files{Inputs: reads}, source)
	if err != nil {
		t.Fatal(err)
	}

	want := slices.Concat([]string{workspace.GoSources, workspace.Attributes}, embeddedPatterns)
	if !slices.Equal(whole.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", whole.Inputs, want)
	}

	if !maps.Equal(parts, pinsHeld) {
		t.Errorf("held = %q, want %q", parts, pinsHeld)
	}

	if len(asked) != 2 || !slices.Equal(asked[0], []string{workspace.GoSources}) {
		t.Errorf("trees asked for = %q, want the Go sources, then the pin files", asked)
	}

	unknown := workspace.Files{Inputs: []string{standIn}}
	if _, _, err := Resolve(t.Context(), unknown, source); err == nil {
		t.Error("Resolve read a stand-in no Discovery is registered for")
	}
}
