// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package action

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// last is an action whose steps end its file, and first one whose steps come
// before other keys, at the least indent YAML allows, with comments between.
const (
	last = `name: last
inputs:
  title: {description: a title}
  body:
runs:
  using: composite
  steps:
  # The first step.
  - shell: bash
    run: |
      cd /tmp

      echo marked
  - uses: ./marked
`
	first = `runs:
 steps:
 - shell: bash
   run: echo marked
 # The end of the steps.
 using: composite
name: first
description: not a step
`
)

// TestItems checks that each composite action is an item, wherever it is, and
// so is one that does not parse, and that no other action or file is.
func TestItems(t *testing.T) {
	const nested, root, broken = ".github/actions/setup/action.yml", "action.yaml", "broken/action.yml"

	got, err := items(t.Context(), tree.Files{
		nested:              last,
		root:                first,
		broken:              "runs: [\n",
		"node/action.yml":   "runs: {using: node24, main: index.js}\n",
		"other/actions.yml": last,
	})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{nested: {nested}, root: {root}, broken: {broken}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

// TestRead checks that the workflow has the action's inputs and its steps, all
// of them and nothing else of the action, and that each line of a step is
// placed where it is in the action.
func TestRead(t *testing.T) {
	both := []string{"body", "title"}

	for name, tc := range map[string]struct {
		contents string
		inputs   []string
		steps    int
	}{
		"steps at the end":         {last, both, 2},
		"steps before other keys":  {first, nil, 1},
		"windows line ends":        {strings.ReplaceAll(last, "\n", "\r\n"), both, 2},
		"no line end at the end":   {strings.TrimSuffix(last, "\n"), both, 2},
		"steps between other keys": {"author: x\n" + first, nil, 1},
	} {
		got, err := Read(tc.contents)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		var parsed struct {
			On struct {
				Call struct {
					Inputs map[string]any `yaml:"inputs"`
				} `yaml:"workflow_call"`
			} `yaml:"on"`
			Jobs map[string]struct {
				Steps []map[string]any `yaml:"steps"`
			} `yaml:"jobs"`
		}

		if err := yaml.Unmarshal([]byte(got.Contents), &parsed); err != nil {
			t.Errorf("%s: %v\n%s", name, err, got.Contents)

			continue
		}

		if inputs := slices.Sorted(maps.Keys(parsed.On.Call.Inputs)); !slices.Equal(inputs, tc.inputs) {
			t.Errorf("%s: inputs %q, want %q", name, inputs, tc.inputs)
		}

		if steps := len(parsed.Jobs["action"].Steps); steps != tc.steps {
			t.Errorf("%s: %d steps, want %d", name, steps, tc.steps)
		}

		if strings.Contains(got.Contents, "not a step") {
			t.Errorf("%s: the workflow holds what comes after the steps:\n%s", name, got.Contents)
		}

		checkPlaces(t, name, tc.contents, got)
	}
}

// checkPlaces checks that each "marked" of the workflow is placed at one of the
// action's, whose file holds contents, and that there is one.
func checkPlaces(t *testing.T, name, contents string, w *Workflow) {
	t.Helper()

	lines := strings.Split(contents, "\n")
	marks := 0

	for i, line := range strings.Split(w.Contents, "\n") {
		column := strings.Index(line, "marked")
		if column < 0 {
			continue
		}

		marks++

		atLine, atColumn := w.Place(i+1, column+1)
		if atLine > len(lines) || !strings.HasPrefix(lines[atLine-1][atColumn-1:], "marked") {
			t.Errorf("%s: line %d, column %d is placed at %d:%d of the action", name, i+1, column+1,
				atLine, atColumn)
		}
	}

	if marks == 0 {
		t.Errorf("%s: the workflow has no marked line", name)
	}
}

// TestPlace checks that a place in the workflow's own lines, before any step, is
// still one a file can have.
func TestPlace(t *testing.T) {
	w, err := Read(first)
	if err != nil {
		t.Fatal(err)
	}

	if line, column := w.Place(1, 1); line != 1 || column != 1 {
		t.Errorf("Place(1, 1) = %d, %d, want 1, 1", line, column)
	}
}

// TestReadFails checks that an action whose steps cannot be shown to actionlint
// line by line is an error, never a workflow with none.
func TestReadFails(t *testing.T) {
	for name, contents := range map[string]string{
		"nothing":        "",
		"does not parse": "runs: [\n",
		"another kind":   "runs: {using: node24, main: index.js}\n",
		"no steps":       "runs:\n  using: composite\n",
		"steps in flow":  "runs:\n  using: composite\n  steps: [{run: ls, shell: bash}]\n",
		"empty steps":    "runs:\n  using: composite\n  steps: []\n",
		"steps a string": "runs:\n  using: composite\n  steps: ls\n",
	} {
		if got, err := Read(contents); err == nil {
			t.Errorf("%s: read as\n%s", name, got.Contents)
		}
	}
}

// A action whose path means another as a pattern reads itself alone,
// and so does the other.
func TestItemsNamedAsPatterns(t *testing.T) {
	source := tree.Files{
		"[setup]/action.yml": last, "s/action.yml": last,
	}

	got, err := items(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(source) {
		t.Errorf("items = %q, want one of each of %d files", got, len(source))
	}

	for file, patterns := range got {
		read, err := source.Matching(t.Context(), patterns)
		if err != nil || !slices.Equal(read, []string{file}) {
			t.Errorf("%s reads %q, %v; want itself alone", file, read, err)
		}
	}
}
