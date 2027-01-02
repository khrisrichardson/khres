// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package paths_test

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/reconcile/paths"
)

// broken is a tree whose Glob fails.
type broken struct{ tree.Files }

// errBroken is why.
var errBroken = errors.New("broken")

// Glob fails.
func (broken) Glob(context.Context, string) ([]string, error) { return nil, errBroken }

// tidy is a generator the tests declare paths of.
const tidy = "go/tidy"

// slashed is a tree that finds a directory by its name with a slash at the end, as
// Dagger's does.
type slashed struct{ tree.Files }

// Exists reports whether a file or directory is at name.
func (s slashed) Exists(ctx context.Context, name string) (bool, error) {
	return s.Files.Exists(ctx, path.Clean(name))
}

// Judge examines each literal path a declaration names, a directory apart from a file
// however the declaration ends it, and finds each that is not there, at the path. One
// that is not there counts as a file.
func TestJudge(t *testing.T) {
	const file, docs, gone = "go.sum", "docs", "documents"

	source := slashed{tree.Files{file: "", docs + "/a.md": "", gone + ".md": ""}}
	reads := func(paths ...string) model.Files { return model.Files{Inputs: paths} }

	for name, tc := range map[string]struct {
		declared           ownership.Declarations
		files, directories []string
		want               []checks.Finding
	}{
		"all there": {
			ownership.Declarations{
				tidy: reads(file, "**/*.go"), "docs/write": reads(".", docs, docs+"/"),
			},
			[]string{file},
			[]string{".", docs, docs + "/"},
			nil,
		},
		"one gone": {
			ownership.Declarations{tidy: reads(file, gone)},
			[]string{gone, file},
			nil,
			[]checks.Finding{{
				URI: gone, Rule: "path-not-there",
				Message: "go/tidy names documents, which is not there",
			}},
		},
	} {
		got, directories, err := paths.Judge(t.Context(), source, tc.declared)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if !slices.Equal(got.Examined, tc.files) {
			t.Errorf("%s: it examined the files %q, want %q", name, got.Examined, tc.files)
		}

		if !slices.Equal(directories, tc.directories) {
			t.Errorf("%s: it examined the directories %q, want %q", name, directories,
				tc.directories)
		}

		if !slices.Equal(got.Found, tc.want) {
			t.Errorf("%s: it found %+v, want %+v", name, got.Found, tc.want)
		}
	}
}

// unreadable is a tree whose Exists fails.
type unreadable struct{ tree.Files }

// Exists fails.
func (unreadable) Exists(context.Context, string) (bool, error) { return false, errBroken }

// A workspace that can't be looked in is no verdict.
func TestJudgeFails(t *testing.T) {
	declared := ownership.Declarations{tidy: {Inputs: []string{"go.sum"}}}

	for name, source := range map[string]tree.Tree{
		"no directories": broken{}, "no path": unreadable{},
	} {
		if got, _, err := paths.Judge(t.Context(), source, declared); !errors.Is(err, errBroken) {
			t.Errorf("%s: Judge = %+v, %v; want %v", name, got, err, errBroken)
		}
	}
}

// A function of a pinned module is left out.
func TestOwn(t *testing.T) {
	source := tree.Files{"dagger.toml": "[modules.own]\nsource = \"tools/own\"\n\n" +
		"[modules.pinned]\nsource = \"github.com/a/b/c@abc\"\n"}
	declared := ownership.Declarations{"own/a": {}, "own/b": {}, "pinned/a": {}}

	got, err := paths.Own(t.Context(), source, declared)
	if err != nil {
		t.Fatal(err)
	}

	if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, []string{"own/a", "own/b"}) {
		t.Errorf("Own = %q, want own/a and own/b", names)
	}

	for name, source := range map[string]tree.Files{
		"no dagger.toml": {}, "a malformed one": {"dagger.toml": "[modules"},
	} {
		if got, err := paths.Own(t.Context(), source, declared); err == nil {
			t.Errorf("%s: Own = %v, want an error", name, got)
		}
	}
}
