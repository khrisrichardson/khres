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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// broken is the file that makes the Discovery of items fail.
const broken = "items/broken"

//nolint:gochecknoinits // the tests register the Discovery of items once, as its owner would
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
}

// workspace returns a workspace whose module has a check and a generator that
// read items, and a check that reads no Discovery, with more in it.
func workspace(more tree.Files) tree.Files {
	files := tree.Files{
		"dagger.toml": "[modules.m]\nsource = \"./m\"\n\n" +
			"[modules.away]\nsource = \"example.com/away@v1\"\n",
		"m/go.mod": "module dagger/m\n",
		"m/main.go": `package main

import "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

var itemsFiles = declaration.Files{Inputs: []string{"test:items"}}

var writeFiles = declaration.Files{Inputs: []string{"test:items"}}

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

// Judge examines dagger.toml, and finds there a skipped check and a skipped generator
// once what they read has something, not one that reads no Discovery, a path below a
// function, or a function skipped for up.
func TestJudge(t *testing.T) {
	skipped := []skip.Function{
		{Module: "m", Name: "write", Action: actionGenerate},
		{Module: "m", Name: "items", Action: actionCheck},
		{Module: "m", Name: "plain", Action: actionCheck},
		{Module: "m", Name: "write/stale", Action: actionCheck},
		{Module: "m", Name: "serve", Action: "up"},
	}

	for name, tc := range map[string]struct {
		files tree.Files
		want  []checks.Finding
	}{
		"no item": {nil, nil},
		"an item": {tree.Files{"items/a": ""}, []checks.Finding{
			{
				URI: declaration.Config, Rule: "skip-would-run",
				Message: "dagger.toml skips m/items, but it would now run: " +
					"test:items finds 1 (items/a); remove the skip",
			},
			{
				URI: declaration.Config, Rule: "skip-would-run",
				Message: "dagger.toml skips m/write, but it would now run: " +
					"test:items finds 1 (items/a); remove the skip",
			},
		}},
	} {
		got, err := Judge(t.Context(), workspace(tc.files), noFetch, skipped)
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
		"unknown/g": {nil, skip.Function{Module: "unknown", Name: "g", Action: actionGenerate}},
	} {
		got, err := Judge(t.Context(), workspace(c.files), noFetch, []skip.Function{c.skip})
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
