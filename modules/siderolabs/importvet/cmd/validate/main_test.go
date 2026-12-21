// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
)

func TestGoverned(t *testing.T) {
	targets := []gomodule.GoModule{
		{Path: "."},
		{Path: "modules/npm/cli"},
		{Path: "modules/npm/cli/api"},
		{Path: "modules/kubernetes-sigs/kustomize"},
	}

	got, ungoverned := governed([]string{
		"modules/npm/cli/api/.importvet.yaml",
		"modules/kubernetes-sigs/kustomize/pkg/.importvet.yaml",
		"modules/npm/cli/api/v1alpha1/.importvet.yaml",
	}, targets)
	if len(ungoverned) != 0 {
		t.Fatalf("ungoverned = %v, want none", ungoverned)
	}

	want := []gomodule.GoModule{
		{Path: "modules/npm/cli/api"},
		{Path: "modules/kubernetes-sigs/kustomize"},
	}

	samePath := func(a, b gomodule.GoModule) bool { return a.Path == b.Path }
	if !slices.EqualFunc(got, want, samePath) {
		t.Errorf("governed = %v, want the innermost module of each, once: %v", got, want)
	}

	// A rule file in no module governs nothing.
	const docs = "docs/.importvet.yaml"

	_, ungoverned = governed([]string{docs}, targets[1:])
	if !slices.Equal(ungoverned, []string{docs}) {
		t.Errorf("ungoverned = %v, want the rule file outside every module", ungoverned)
	}
}
