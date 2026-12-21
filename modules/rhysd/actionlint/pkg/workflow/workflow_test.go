// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workflow

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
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
