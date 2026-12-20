// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// A Discovery reads a tree held in memory as it reads Dagger's,
// so the tests run with no Dagger engine.

// marked stands in the tests for a stand-in a reader holds by part: each YAML
// file with a marked line, of which a reader holds those lines. mark is what
// marks a line, and markedLine a line it marks.
const (
	marked     = "test:marked"
	mark       = "# mark"
	markedLine = "a: b " + mark + "\n"
)

// The patterns of the files the tests' discoveries read: Go's sources and
// modules.
const (
	goSources = "**/*.go"
	goMods    = "**/go.mod"
)

// withMarked registers the Discovery of marked until t ends.
func withMarked(t *testing.T) {
	t.Helper()

	find := func(ctx context.Context, source tree.Tree) ([]string, error) {
		matches, err := source.Search(ctx, mark, model.YAMLFiles)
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
		StandsIn: marked, From: model.YAMLFiles, Find: find, Holds: holds,
	}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { delete(registry, marked) })
}

// modules stands in the tests for a stand-in a reader holds whole: every file
// below each directory with a go.mod.
const modules = "test:modules"

// withModules registers the Discovery of modules until t ends.
func withModules(t *testing.T) {
	t.Helper()

	find := func(ctx context.Context, source tree.Tree) ([]string, error) {
		mods, err := source.Matching(ctx, []string{goMods})
		if err != nil {
			return nil, err
		}

		var out []string
		for _, m := range mods {
			out = append(out, path.Join(path.Dir(m), "**"))
		}

		return out, nil
	}

	if err := add(registry, &Discovery{
		StandsIn: modules, From: []string{goMods}, Find: find,
	}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { delete(registry, modules) })
}

// inModule is a file of the Go module, which holds a marked line, and
// elsewhere a YAML file outside it, which holds one too.
const (
	inModule  = "m/env.yaml"
	elsewhere = "other/x.yaml"
)

// markedHeld is what a reader of marked holds of workspaceFiles.
var markedHeld = map[string]string{inModule: markedLine, elsewhere: markedLine}

// workspaceFiles is the workspace the tests find in: a Go module, and two
// marked YAML files, one in it.
var workspaceFiles = tree.Files{
	"m/go.mod":  "module m\n",
	"m/main.go": "package main\n",
	inModule:    "name: env\n" + markedLine,
	elsewhere:   markedLine,
}

// Discover finds, for each stand-in it reads, the files its Discovery finds.
func TestDiscover(t *testing.T) {
	withMarked(t)
	withModules(t)

	reads := []string{modules, marked, model.Attributes}

	got, err := Discover(t.Context(), workspaceFiles, reads)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		modules: {"m/**"},
		marked:  {inModule, elsewhere},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Discover = %q, want %q", got, want)
	}
}

// Held holds of each file a Discovery with Holds finds what it holds, and
// nothing of what a Discovery without finds.
func TestHeld(t *testing.T) {
	withMarked(t)
	withModules(t)

	reads := []string{marked, modules}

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
	withModules(t)

	var asked [][]string

	source := func(f model.Files) tree.Tree {
		asked = append(asked, f.Inputs)

		return workspaceFiles
	}

	reads := []string{modules, marked, model.Attributes}

	whole, parts, err := Resolve(t.Context(), model.Files{Inputs: reads}, source)
	if err != nil {
		t.Fatal(err)
	}

	want := slices.Sorted(slices.Values([]string{goMods, model.Attributes, "m/**"}))
	if !slices.Equal(whole.Inputs, want) {
		t.Errorf("Inputs = %q, want %q", whole.Inputs, want)
	}

	if !maps.Equal(parts, markedHeld) {
		t.Errorf("held = %q, want %q", parts, markedHeld)
	}

	if len(asked) != 2 || !slices.Equal(asked[1], []string{goMods}) {
		t.Errorf("trees asked for = %q, want the YAML files, then the go.mod files", asked)
	}

	unknown := model.Files{Inputs: []string{standIn}}
	if _, _, err := Resolve(t.Context(), unknown, source); err == nil {
		t.Error("Resolve read a stand-in no Discovery is registered for")
	}
}

// Resolve refuses a Files whose Discoveries find nothing, naming each that
// found nothing and none that found something, and the Discover the plan reads
// them with does not.
func TestResolveRefusesWhatExaminesNothing(t *testing.T) {
	withMarked(t)
	withModules(t)

	reads := model.Files{Inputs: []string{modules, marked}}

	for _, c := range []struct {
		name  string
		files tree.Files
		want  []string
	}{
		{name: "neither", files: tree.Files{}, want: []string{marked, modules}},
		{name: "no module", files: tree.Files{elsewhere: markedLine}, want: []string{modules}},
		{name: "no mark", files: tree.Files{"m/go.mod": "module m\n"}, want: []string{marked}},
	} {
		_, _, err := Resolve(t.Context(), reads, func(model.Files) tree.Tree { return c.files })

		var refused *ExaminedNothingError
		if !errors.As(err, &refused) || !slices.Equal(refused.StandIns, c.want) {
			t.Errorf("%s: Resolve = %v; want a refusal naming %q", c.name, err, c.want)
		}

		if _, err := Discover(t.Context(), c.files, reads.Inputs); err != nil {
			t.Errorf("%s: Discover = %v; want what it finds, nothing included", c.name, err)
		}
	}
}
