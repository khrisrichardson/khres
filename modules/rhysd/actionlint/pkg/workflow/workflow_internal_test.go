// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workflow

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The workflows the tests find: one of each extension actionlint takes, and a
// generated one.
const (
	yamlWorkflow      = ".github/workflows/check.yaml"
	ymlWorkflow       = ".github/workflows/release.yml"
	generatedWorkflow = ".github/workflows/stub.yaml"
	// workflowBody is what each workflow holds; the tests read only paths.
	workflowBody = "on: push\n"
)

// workflows is the workspace the tests find in: a workflow of each
// extension, a generated one, a file below .github/workflows, which actionlint
// does not take, a local action, and a file that is no workflow.
var workflows = tree.Files{
	yamlWorkflow:                       workflowBody,
	ymlWorkflow:                        workflowBody,
	".github/workflows/stub.yaml":      workflowBody,
	".github/workflows/nested/x.yaml":  workflowBody,
	".github/workflows/notes.md":       "Workflows.\n",
	".github/actions/setup/action.yml": "runs: {using: composite, steps: []}\n",
	declaration.Attributes:             ".github/workflows/stub.yaml linguist-generated=true\n",
}

// Each workflow, generated or not, is an item, keyed by its path, that reads
// itself.
func TestItems(t *testing.T) {
	got, err := items(t.Context(), workflows)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		yamlWorkflow:      {yamlWorkflow},
		ymlWorkflow:       {ymlWorkflow},
		generatedWorkflow: {generatedWorkflow},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

// A workflow reads each workflow of the repository its jobs call, once, and no
// more: not what those call in turn, nor one that is missing, of another
// repository, or a step's action. One that does not parse reads itself alone.
func TestItemsCalled(t *testing.T) {
	const caller, middle, last, broken = ".github/workflows/z.yaml", ".github/workflows/b.yaml",
		".github/workflows/c.yml", ".github/workflows/broken.yaml"

	got, err := items(t.Context(), tree.Files{
		caller: `on: push
jobs:
  first: {uses: ./.github/workflows/b.yaml}
  again: {uses: ./.github/workflows/b.yaml}
  gone: {uses: ./.github/workflows/gone.yaml}
  other: {uses: octo/repo/.github/workflows/c.yml@v1}
  steps:
    runs-on: ubuntu-latest
    steps:
    - uses: ./.github/workflows/c.yml
`,
		middle: "jobs:\n  odd: [uses]\n  next:\n    uses: ./.github/workflows/c.yml\n",
		last:   workflowBody,
		broken: "jobs: [\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		caller: {middle, caller},
		middle: {middle, last},
		last:   {last},
		broken: {broken},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

// Configuration finds either file actionlint reads, directly in .github alone,
// and names no path a workspace must have.
func TestConfiguration(t *testing.T) {
	const yamlConfig, ymlConfig = ".github/actionlint.yaml", ".github/actionlint.yml"

	got, err := tree.Files{
		yamlConfig: "", ymlConfig: "", "actionlint.yaml": "",
		".github/workflows/actionlint.yaml": "", ".github/actionlint.md": "",
	}.Matching(t.Context(), []string{Configuration})
	if err != nil {
		t.Fatal(err)
	}

	slices.Sort(got)

	if want := []string{yamlConfig, ymlConfig}; !slices.Equal(got, want) {
		t.Errorf("Configuration matches %q, want %q", got, want)
	}

	if discovery.Literal(Configuration) {
		t.Errorf("%s is a literal path, so a workspace with no configuration fails", Configuration)
	}
}

// Importing the package registers the collection, which the engine then
// finds by its name.
func TestRegistered(t *testing.T) {
	d, err := discovery.Collection(Files)
	if err != nil {
		t.Fatal(err)
	}

	if d.Items == nil {
		t.Errorf("collection %s has no Items", Files)
	}
}

// A workflow whose path means another as a pattern reads itself alone,
// and so does the other.
func TestItemsNamedAsPatterns(t *testing.T) {
	source := tree.Files{
		".github/workflows/[check].yaml": workflowBody, ".github/workflows/c.yaml": workflowBody,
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
