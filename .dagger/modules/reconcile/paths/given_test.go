// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package paths_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/reconcile/paths"
)

// items is a collection whose items each read one file of docs.
const items = "planted:items"

func TestMain(m *testing.M) {
	discovery.Register(&discovery.Discovery{
		StandsIn: items, From: []string{"docs/**"},
		Items: func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
			files, err := source.Matching(ctx, []string{"docs/?.md"})
			if err != nil {
				return nil, fmt.Errorf("find the items: %w", err)
			}

			out := map[string][]string{}
			for _, file := range files {
				out[file] = []string{tree.Exactly(file)}
			}

			return out, nil
		},
	})
	m.Run()
}

// A judgment that holds nothing examines the workspace's configuration, and any other is left.
func TestAddConfig(t *testing.T) {
	for name, tc := range map[string]struct{ examined, directories, want []string }{
		"nothing":     {nil, nil, []string{declaration.Config}},
		"a file":      {[]string{"a"}, nil, []string{"a"}},
		"a directory": {nil, []string{"docs"}, nil},
	} {
		judgment := &checks.Judgment{Examined: tc.examined}
		paths.AddConfig(judgment, tc.directories)

		if !slices.Equal(judgment.Examined, tc.want) {
			t.Errorf("%s: examined %q, want %q", name, judgment.Examined, tc.want)
		}
	}
}

// A function that Dagger gives a file its declaration leaves out is found at the file, however
// few it leaves out, and one that reads all it is given is not.
func TestAddGiven(t *testing.T) {
	const a, b, c, code = "docs/a.md", "docs/b.md", "docs/[c].md", "main.go"

	source := tree.Files{a: "", b: "", c: "", code: ""}

	for name, tc := range map[string]struct {
		reads model.Files
		given []string
		want  []string
	}{
		"all":          {model.Files{Inputs: []string{"docs/**"}}, []string{c, a, b}, nil},
		"by directory": {model.Files{Inputs: []string{"docs"}}, []string{c, a, b}, nil},
		"every file":   {model.Files{Inputs: model.AllFiles}, []string{c, a, b}, nil},
		"none given":   {model.Files{Inputs: []string{a}}, nil, nil},
		"one left out": {model.Files{Inputs: []string{a, tree.Exactly(c)}}, []string{c, a, b}, []string{
			b, "go/tidy is given docs/b.md by its argument source, which its declaration leaves out, " +
				"so a change there would not run it: state it as an input, or have the argument ignore it",
		}},
		"each item": {
			model.Files{Collection: items, Inputs: []string{code}}, []string{a, b, code}, nil,
		},
		"no inputs": {model.Files{}, []string{a, b}, []string{
			a, "go/tidy is given docs/a.md and 1 more by its argument source, which its declaration " +
				"leaves out, so a change there would not run it: state it as an input, or have the " +
				"argument ignore it",
		}},
	} {
		judgment := &checks.Judgment{Examined: []string{b}}

		err := paths.AddGiven(t.Context(), judgment, source,
			ownership.Declarations{tidy: tc.reads}, []declarations.Given{
				{Function: tidy, Argument: "source", Files: tc.given},
				{Function: "go/tidy/stale", Argument: "source", Files: []string{code}},
			})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		var want []checks.Finding
		if tc.want != nil {
			want = []checks.Finding{{URI: tc.want[0], Rule: "input-left-out", Message: tc.want[1]}}
		}

		if !slices.Equal(judgment.Found, want) {
			t.Errorf("%s: it found %+v\nwant %+v", name, judgment.Found, want)
		}

		examined := slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(tc.given), b))))
		if !slices.Equal(judgment.Examined, examined) {
			t.Errorf("%s: it examined %q, want %q", name, judgment.Examined, examined)
		}
	}

	err := paths.AddGiven(t.Context(), &checks.Judgment{}, source,
		ownership.Declarations{tidy: {Inputs: []string{"none:such"}}},
		[]declarations.Given{{Function: tidy, Files: []string{a}}})
	if err == nil {
		t.Error("AddGiven passed a declaration it can't read")
	}
}

// A name in a file of data that is no function's is found at the file, by its line.
func TestAddNames(t *testing.T) {
	judgment := &checks.Judgment{Examined: []string{"z"}}
	paths.AddNames(judgment, []string{model.DataFile}, []declarations.Misnamed{
		{Name: "py/lnt", File: model.DataFile, Line: 2},
	})

	want := []checks.Finding{{
		URI: model.DataFile, Rule: "function-not-there",
		Message: "line 2 names py/lnt, which is no generator or check there, so what it states " +
			"holds for none",
	}}
	if !slices.Equal(judgment.Found, want) {
		t.Errorf("it found %+v\nwant %+v", judgment.Found, want)
	}

	if !slices.Equal(judgment.Examined, []string{model.DataFile, "z"}) {
		t.Errorf("it examined %q", judgment.Examined)
	}
}

// A function that the file beside its module doesn't declare is noted, and one of a module with
// no such file is not.
func TestUndeclared(t *testing.T) {
	const file = "ci/py/" + model.DataFile

	all := model.Files{Inputs: model.AllFiles, History: true}
	source := tree.Files{model.Config: "[modules.py]\nsource = \"ci/py\"\n" +
		"[modules.go]\nsource = \"ci/go\"\n"}
	declared := ownership.Declarations{
		"py/test": all, "py/lint": {Inputs: []string{"a"}}, "py/build": all, tidy: all,
	}

	got, err := paths.Undeclared(t.Context(), source, declared, []string{file})

	want := []string{
		"every change runs py/build, which ci/py/declarations.yaml does not declare",
		"every change runs py/test, which ci/py/declarations.yaml does not declare",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Undeclared = %q, %v\nwant %q", got, err, want)
	}

	if _, err := paths.Undeclared(t.Context(), tree.Files{}, declared, nil); err == nil {
		t.Error("Undeclared passed a workspace with no configuration")
	}
}
