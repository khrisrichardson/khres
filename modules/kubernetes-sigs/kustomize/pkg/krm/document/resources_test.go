// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package document_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/document"
)

// The apiVersion and kind the Resources tests look for, and a document of
// them named name.
const (
	gitAPI  = "git.example.com/v1alpha1"
	gitKind = "Transformer"
)

func transformer(apiVersion, name string) string {
	return "apiVersion: " + apiVersion + "\nkind: " + gitKind + "\nmetadata:\n  name: " + name + "\n"
}

// Resources finds a document by its apiVersion and kind in any YAML file,
// whatever its directory, and not a file at a familiar path that holds
// another kind, another API's document of the kind, or one .krmignore leaves
// out.
func TestResources(t *testing.T) {
	source := tree.Files{
		"anywhere/deep/pins.yml": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n" +
			"---\n" + transformer(gitAPI, "found"),
		"krm/transformers/git/resources.yaml": "apiVersion: v1\nkind: ConfigMap\n" +
			"metadata:\n  name: other-kind\n",
		"other/resources.yaml": transformer("cli.example.com/v1alpha1", "other-api"),
		"quoted.yaml": "apiVersion: " + gitAPI + "\nkind: \"Transformer\"\n" +
			"metadata:\n  name: quoted\n",
		"examples/transformer.yaml": transformer(gitAPI, "ignored"),
		"README.md":                 transformer(gitAPI, "not-yaml"),
		".krmignore":                "examples/\n",
	}

	got, err := document.Resources(t.Context(), source, gitAPI, gitKind)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(got))
	for _, r := range got {
		names = append(names, r.File+":"+r.Node.GetName())
	}

	want := []string{"anywhere/deep/pins.yml:found", "quoted.yaml:quoted"}
	if !slices.Equal(names, want) {
		t.Errorf("Resources = %v, want %v", names, want)
	}

	ofAnyAPI, err := document.Resources(t.Context(), source, "", gitKind)
	if err != nil {
		t.Fatal(err)
	}

	if len(ofAnyAPI) != 3 {
		t.Errorf("Resources of any apiVersion found %d, want 3: %v", len(ofAnyAPI), ofAnyAPI)
	}
}

// Of keeps the documents of the apiVersion and kind alone, in order.
func TestOf(t *testing.T) {
	contents := transformer(gitAPI, "a") + "---\n" + transformer("v1", "b") +
		"---\napiVersion: " + gitAPI + "\nkind: Other\nmetadata:\n  name: c\n---\n" +
		transformer(gitAPI, "d")

	nodes, err := document.Of(contents, gitAPI, gitKind)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		names = append(names, n.GetName())
	}

	if !slices.Equal(names, []string{"a", "d"}) {
		t.Errorf("Of = %v, want [a d]", names)
	}

	if _, err := document.Of("kind: [", gitAPI, gitKind); err == nil {
		t.Error("Of of a malformed stream succeeded")
	}
}
