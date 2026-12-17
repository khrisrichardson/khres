// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package function

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// The toolchains the tests find in: a pin transformer, the library its go.mod
// replaces, and a toolchain with a Transformer API but no KRM function.
const (
	transformer = "modules/a/transformer"
	library     = "modules/a/library"
	apiOnly     = "modules/a/api-only"
)

// toolchains is the workspace the tests find in.
var toolchains = tree.Files{
	transformer + "/go.mod":                   "module t\n\ngo 1.27\n\nreplace l => ../library\n",
	transformer + "/" + API + "/types.go":     "package v1alpha1\n",
	transformer + "/" + Function + "/main.go": "package main\n",
	library + "/go.mod":                       "module l\n",
	library + "/library.go":                   "package library\n",
	apiOnly + "/go.mod":                       "module o\n",
	apiOnly + "/" + API + "/types.go":         "package v1alpha1\n",
}

// A pin transformer is built from its own Go packages and those of each
// directory its go.mod replaces; a toolchain with no KRM function is none.
func TestBuiltFrom(t *testing.T) {
	got, err := builtFrom(t.Context(), toolchains)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		library + "/**/*.go", library + "/**/go.mod", library + "/**/go.sum",
		transformer + "/**/*.go", transformer + "/**/go.mod", transformer + "/**/go.sum",
	}
	if !slices.Equal(got, want) {
		t.Errorf("builtFrom = %q, want %q", got, want)
	}
}

// Importing the package registers PinTransformers, which the engine then finds.
func TestRegistered(t *testing.T) {
	if err := discovery.Unregistered([]string{PinTransformers}); err != nil {
		t.Fatal(err)
	}

	found, err := discovery.Discover(t.Context(), toolchains, []string{PinTransformers})
	if err != nil {
		t.Fatal(err)
	}

	if len(found[PinTransformers]) == 0 {
		t.Errorf("Discover found nothing for %s", PinTransformers)
	}
}
