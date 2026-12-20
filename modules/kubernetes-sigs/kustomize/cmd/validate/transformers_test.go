// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// transformer returns a git Transformer named name, with annotations, YAML at
// the indentation of metadata's fields, in its metadata.
func transformer(name, annotations string) string {
	return `apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: ` + name + `
` + annotations + `spec:
  gitRepository:
    url: https://github.com/siderolabs/talos.git
`
}

// execFunction is the annotation that declares an exec KRM function.
const execFunction = `  annotations:
    config.kubernetes.io/function: |
      exec:
        path: /go/src/example.com/cmd/transform/transform
`

// A Transformer that declares a KRM function, in either of the annotations
// kustomize reads, is reported; one that only keeps itself out of the output,
// one .krmignore leaves out, and another kind with the annotation are not.
func TestDeclaringFunctions(t *testing.T) {
	source := tree.Files{
		".krmignore": "examples/\n",
		"a/krm/transformers/resources.yaml": transformer("exec", execFunction) + "---\n" +
			transformer("local", "  annotations:\n"+
				"    config.kubernetes.io/local-config: \"true\"\n"),
		"b/transformer.yaml": transformer("legacy", "  annotations:\n"+
			"    config.k8s.io/function: |\n      container:\n        image: x\n"),
		"examples/transformer.yaml": transformer("example", execFunction),
		"c/configmap.yaml": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n" +
			execFunction,
	}

	got, err := declaringFunctions(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"a/krm/transformers/resources.yaml: exec",
		"b/transformer.yaml: legacy",
	}
	if !slices.Equal(got, want) {
		t.Errorf("declaringFunctions = %q, want %q", got, want)
	}
}
