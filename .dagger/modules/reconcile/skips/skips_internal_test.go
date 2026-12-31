// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package skips

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// broken is the file that makes the Discovery of items fail.
const broken = "items/broken"

// brokenBox is the file that makes the collection of boxes fail.
const brokenBox = "boxes/broken"

//nolint:gochecknoinits // the tests register their Discoveries once, as their owners would
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: "test:items",
		From:     []string{"items/*"},
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			if ok, err := source.Exists(ctx, broken); ok || err != nil {
				return nil, errors.Join(errors.New("broken item"), err)
			}

			return source.Matching(ctx, []string{"items/*"})
		},
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: "test:boxes",
		From:     []string{"boxes/**"},
		Items: func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
			if ok, err := source.Exists(ctx, brokenBox); ok || err != nil {
				return nil, errors.Join(errors.New("broken box"), err)
			}

			boxes, err := source.Glob(ctx, "boxes/*")

			found := map[string][]string{}
			for _, box := range boxes {
				found[strings.TrimSuffix(box, "/")] = []string{box + "**"}
			}

			return found, err
		},
	})
}

// workspace returns a workspace whose module has a check and a generator that read
// items, a collection of boxes, one that reads items too, one no package registers, and
// a check that reads no Discovery, with more in it.
func workspace(more tree.Files) tree.Files {
	files := tree.Files{
		"dagger.toml": "[modules.m]\nsource = \"./m\"\n\n" +
			"[modules.away]\nsource = \"example.com/away@v1\"\n",
		"m/go.mod": "module dagger/m\n",
		"m/main.go": `package main

import "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

var itemsFiles = declaration.Files{Inputs: []string{"test:items"}}

var writeFiles = declaration.Files{Inputs: []string{"test:items"}}

var boxesFiles = declaration.Files{Collection: "test:boxes"}

var packedFiles = declaration.Files{
	Collection: "test:boxes", Inputs: []string{"test:items"},
}

var unknownFiles = declaration.Files{Collection: "test:unknown"}

var plainFiles = declaration.Files{Inputs: []string{"items/*"}}
`,
	}
	maps.Copy(files, more)

	return files
}

// noFetch is a Fetch of a workspace that fetches no module.
func noFetch(context.Context, string) (tree.Tree, string, error) {
	return nil, "", errors.New("fetched a module")
}

// staleFinding returns the finding that the skip of name is stale, given what it finds.
func staleFinding(name, finds string) checks.Finding {
	return checks.Finding{
		URI: declaration.Config, Rule: "skip-would-run",
		Message: "dagger.toml skips m/" + name + ", but it would now run: " + finds +
			"; remove the skip",
	}
}

// Judge examines dagger.toml, and finds there each skipped check or generator, a check
// of a collection's items among them, once all it reads has something. It finds none
// that reads no Discovery, no generator's stale check or other path below a function,
// and no function skipped for up.
func TestJudge(t *testing.T) {
	const item, box = "test:items finds 1 (items/a)", "test:boxes finds 1 (boxes/b)"

	skipped := []skip.Function{
		{Module: "m", Name: "write", Action: actionGenerate},
		{Module: "m", Name: "items", Action: actionCheck},
		{Module: "m", Name: "items/below", Action: actionCheck},
		{Module: "m", Name: "plain", Action: actionCheck},
		{Module: "m", Name: "write/stale", Action: actionCheck},
		{Module: "m", Name: "boxes", Action: actionCheck},
		{Module: "m", Name: "boxes/lint", Action: actionCheck},
		{Module: "m", Name: "boxes/write/stale", Action: actionCheck},
		{Module: "m", Name: "packed/lint", Action: actionCheck},
		{Module: "m", Name: "serve", Action: "up"},
	}

	for name, tc := range map[string]struct {
		files tree.Files
		want  []checks.Finding
	}{
		"nothing": {nil, nil},
		"an item": {tree.Files{"items/a": ""}, []checks.Finding{
			staleFinding("items", item), staleFinding("write", item),
		}},
		"a box": {tree.Files{"boxes/b/c": ""}, []checks.Finding{
			staleFinding("boxes", box), staleFinding("boxes/lint", box),
		}},
		"both": {tree.Files{"items/a": "", "boxes/b/c": "", "boxes/b/d": ""}, []checks.Finding{
			staleFinding("boxes", box), staleFinding("boxes/lint", box),
			staleFinding("items", item), staleFinding("packed/lint", box+"; "+item),
			staleFinding("write", item),
		}},
	} {
		got, err := Judge(t.Context(), workspace(tc.files), noFetch, skipped, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if want := []string{declaration.Config}; !slices.Equal(got.Examined, want) {
			t.Errorf("%s: it examined %q, want %q", name, got.Examined, want)
		}

		if !slices.Equal(got.Found, tc.want) {
			t.Errorf("%s: it found %+v, want %+v", name, got.Found, tc.want)
		}
	}
}

// Judge finds each generator that follows the network and whose stale check is on, whichever way
// a skip writes its name, and none of the rest.
func TestJudge_Network(t *testing.T) {
	generators := ownership.Declarations{
		"m/moves":        {Network: true},
		"m/server-moves": {Network: true},
		"m/write":        {},
	}
	first := skip.Function{Module: "m", Name: "moves/stale", Action: actionCheck}
	second := skip.Function{Module: "m", Name: "serverMoves/stale", Action: actionCheck}

	for name, tc := range map[string]struct {
		skipped []skip.Function
		want    []string
	}{
		"both on":  {nil, []string{"m/moves/stale", "m/server-moves/stale"}},
		"one on":   {[]skip.Function{second}, []string{`check.skip = ["moves/stale"] to [modules.m]`}},
		"both off": {[]skip.Function{first, second}, nil},
	} {
		got, err := Judge(t.Context(), workspace(nil), noFetch, tc.skipped, generators)
		if err != nil {
			t.Fatal(err)
		}

		if len(got.Found) != len(tc.want) {
			t.Errorf("%s: it found %+v, want %d", name, got.Found, len(tc.want))

			continue
		}

		for i, want := range tc.want {
			if f := got.Found[i]; f.Rule != "network-stale-check" || !strings.Contains(f.Message, want) {
				t.Errorf("%s: it found %+v, want %q in it", name, f, want)
			}
		}
	}
}

// Judge says why it cannot judge a skip: its module's source cannot be fetched,
// or what its function reads cannot be found.
func TestJudgeFails(t *testing.T) {
	for want, c := range map[string]struct {
		files tree.Files
		skip  skip.Function
	}{
		"fetched a module": {nil, skip.Function{Module: "away", Name: "c", Action: actionCheck}},
		"find what m/items reads: ": {
			tree.Files{broken: ""}, skip.Function{Module: "m", Name: "items", Action: actionCheck},
		},
		"broken box": {
			tree.Files{brokenBox: ""}, skip.Function{Module: "m", Name: "boxes/lint", Action: actionCheck},
		},
		"test:unknown": {
			nil, skip.Function{Module: "m", Name: "unknown/lint", Action: actionCheck},
		},
		"unknown/g": {nil, skip.Function{Module: "unknown", Name: "g", Action: actionGenerate}},
	} {
		got, err := Judge(t.Context(), workspace(c.files), noFetch, []skip.Function{c.skip}, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Judge = %+v, %v, want an error that says %q", got, err, want)
		}
	}
}

// skippedCheck is the skip the cases below name.
const skippedCheck = "talos-validate/patches"

// templates is a stand-in the cases below read.
const templates = "omni:templates"

// TestStaleSkip checks that a skip is stale only when every Discovery its
// function reads finds something, and that the error names the skip and what
// each finds.
func TestStaleSkip(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name  string
		found map[string][]string
		want  string
	}{
		{name: "reads no Discovery", found: map[string][]string{}},
		{name: "finds nothing", found: map[string][]string{templates: nil}},
		{
			name: "one of two finds nothing",
			found: map[string][]string{
				templates: {"clusters/a.yaml"}, "talos:fleets": {},
			},
		},
		{
			name: "every one finds something",
			found: map[string][]string{
				templates:      {"clusters/a.yaml", "clusters/b.yaml"},
				"talos:fleets": {"fleets/kustomization.yaml"},
			},
			want: "dagger.toml skips " + skippedCheck + ", but it would now run: " +
				"omni:templates finds 2 (clusters/a.yaml, clusters/b.yaml); " +
				"talos:fleets finds 1 (fleets/kustomization.yaml); remove the skip",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if got := staleSkip(skippedCheck, c.found); got != c.want {
				t.Errorf("staleSkip = %q, want %q", got, c.want)
			}
		})
	}
}
