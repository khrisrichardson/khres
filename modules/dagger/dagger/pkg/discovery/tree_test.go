// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// The engine's discoveries read a tree held in memory as they read Dagger's,
// so they test with no Dagger engine.

// marked stands in the tests for a stand-in a reader holds by part: each YAML
// file with a marked line, of which a reader holds those lines. mark is what
// marks a line, and markedLine a line it marks.
const (
	marked     = "test:marked"
	mark       = "# mark"
	markedLine = "a: b " + mark + "\n"
)

// withMarked registers the Discovery of marked until t ends.
func withMarked(t *testing.T) {
	t.Helper()

	find := func(ctx context.Context, source tree.Tree) ([]string, error) {
		matches, err := source.Search(ctx, mark, workspace.YAMLFiles)
		if err != nil {
			return nil, err
		}

		var out []string
		for _, m := range matches {
			out = append(out, m.File)
		}

		return out, nil
	}
	holds := func(ctx context.Context, source tree.Tree, files []string) (map[string]string, error) {
		matches, err := source.Search(ctx, mark, files)
		if err != nil {
			return nil, err
		}

		out := map[string]string{}
		for _, m := range matches {
			out[m.File] += strings.TrimSuffix(m.Lines, "\n") + "\n"
		}

		return out, nil
	}

	if err := add(registry, &Discovery{
		StandsIn: marked, From: workspace.YAMLFiles, Find: find, Holds: holds,
	}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { delete(registry, marked) })
}

// embedded is the file the Go module embeds, which holds a marked line, and
// elsewhere a YAML file the Go module does not embed, which holds one too.
const (
	embedded  = "m/env.yaml"
	elsewhere = "other/x.yaml"
)

// markedHeld is what a reader of marked holds of workspaceFiles.
var markedHeld = map[string]string{embedded: markedLine, elsewhere: markedLine}

// embeddedPatterns are the patterns of what the Go module embeds.
var embeddedPatterns = []string{embedded, embedded + "/**", "m/static", "m/static/**"}

// workspaceFiles is the workspace the tests find in: a Go module that embeds
// a file, and two marked YAML files.
var workspaceFiles = tree.Files{
	"m/go.mod": "module m\n",
	"m/main.go": "package main\n\n//go:embed env.yaml\nvar env string\n\n" +
		"//go:embed all:static\nvar static embed.FS\n",
	embedded:  "name: env\n" + markedLine,
	elsewhere: markedLine,
}

// Discover finds, for each stand-in it reads, the files its Discovery finds.
func TestDiscover(t *testing.T) {
	withMarked(t)

	reads := []string{
		workspace.GoEmbeds, workspace.GoModuleFiles, marked, workspace.Attributes,
	}

	got, err := Discover(t.Context(), workspaceFiles, reads)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		workspace.GoEmbeds:      embeddedPatterns,
		workspace.GoModuleFiles: {"m/**"},
		marked:                  {embedded, elsewhere},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Discover = %q, want %q", got, want)
	}
}

// Held holds of each file a Discovery with Holds finds what it holds, and
// nothing of what a Discovery without finds.
func TestHeld(t *testing.T) {
	withMarked(t)

	reads := []string{marked, workspace.GoEmbeds}

	got, err := Held(t.Context(), workspaceFiles, reads)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || !maps.Equal(got[marked], markedHeld) {
		t.Errorf("Held = %q, want %q", got, markedHeld)
	}
}

// Resolve puts what each discovery finds in place of its stand-in, finding
// each in the tree for what it reads, and holds what a Discovery with Holds
// finds by part.
func TestResolve(t *testing.T) {
	withMarked(t)

	var asked [][]string

	source := func(f workspace.Files) tree.Tree {
		asked = append(asked, f.Inputs)

		return workspaceFiles
	}

	reads := []string{workspace.GoEmbeds, marked, workspace.Attributes}

	whole, parts, err := Resolve(t.Context(), workspace.Files{Inputs: reads}, source)
	if err != nil {
		t.Fatal(err)
	}

	want := slices.Concat([]string{workspace.GoSources, workspace.Attributes}, embeddedPatterns)
	if !slices.Equal(whole.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", whole.Inputs, want)
	}

	if !maps.Equal(parts, markedHeld) {
		t.Errorf("held = %q, want %q", parts, markedHeld)
	}

	if len(asked) != 2 || !slices.Equal(asked[0], []string{workspace.GoSources}) {
		t.Errorf("trees asked for = %q, want the Go sources, then the YAML files", asked)
	}

	unknown := workspace.Files{Inputs: []string{standIn}}
	if _, _, err := Resolve(t.Context(), unknown, source); err == nil {
		t.Error("Resolve read a stand-in no Discovery is registered for")
	}
}
