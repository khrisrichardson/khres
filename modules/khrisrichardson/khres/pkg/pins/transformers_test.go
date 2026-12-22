// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
)

// functionsTree is a workspace with a KRM function that serves a config API and
// builds on a library its go.mod replaces, a formatter that serves none, each
// where no convention puts it, and a module that is neither.
var functionsTree = tree.Files{
	"lib/go.mod":   "module example.com/lib\n",
	"lib/fn/fn.go": "package fn\n\nimport _ \"" + krmfunction.Framework + "\"\n",

	"tools/pin/go.mod":          "module example.com/pin\n\nreplace example.com/lib => ../../lib\n",
	"tools/pin/config/types.go": "package config\n\n//go:embed crd.yaml\nvar crd string\n",
	"tools/pin/config/crd.yaml": "kind: CustomResourceDefinition\nspec:\n  group: pin.example.com\n",
	"tools/pin/run/main.go": "package main\n\nimport (\n\t_ \"example.com/lib/fn\"\n" +
		"\t_ \"example.com/pin/config\"\n)\n",

	"format/go.mod":  "module example.com/format\n",
	"format/main.go": "package main\n\nimport \"" + krmfunction.Framework + "\"\n",

	"other/go.mod":  "module example.com/other\n",
	"other/main.go": "package main\n",
}

// What the pin transformers are built from follows the KRM functions found,
// the formatter among them: the packages of each function's module, wherever
// it lies, and of the library its go.mod replaces, and nothing of a module
// that holds none.
func TestTransformerFilesFollowTheFunctions(t *testing.T) {
	got, err := transformerFiles(t.Context(), functionsTree)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"format/**/*.go", "format/**/go.mod", "format/**/go.sum",
		"lib/**/*.go", "lib/**/go.mod", "lib/**/go.sum",
		"tools/pin/**/*.go", "tools/pin/**/go.mod", "tools/pin/**/go.sum",
		"tools/pin/config/crd.yaml", "tools/pin/config/crd.yaml/**",
	}
	if !slices.Equal(got, want) {
		t.Errorf("transformerFiles =\n%q\nwant\n%q", got, want)
	}
}
