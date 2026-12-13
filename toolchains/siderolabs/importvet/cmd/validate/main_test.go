// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

func TestGoverned(t *testing.T) {
	targets := []workspace.GoModule{
		{Path: "."},
		{Path: "toolchains/npm/cli"},
		{Path: "toolchains/npm/cli/api"},
		{Path: "toolchains/kubernetes-sigs/kustomize"},
	}

	got, err := governed([]string{
		"toolchains/npm/cli/api/.importvet.yaml",
		"toolchains/kubernetes-sigs/kustomize/pkg/.importvet.yaml",
		"toolchains/npm/cli/api/v1alpha1/.importvet.yaml",
	}, targets)
	if err != nil {
		t.Fatal(err)
	}

	want := []workspace.GoModule{
		{Path: "toolchains/npm/cli/api"},
		{Path: "toolchains/kubernetes-sigs/kustomize"},
	}

	samePath := func(a, b workspace.GoModule) bool { return a.Path == b.Path }
	if !slices.EqualFunc(got, want, samePath) {
		t.Errorf("governed = %v, want the innermost module of each, once: %v", got, want)
	}

	// A rule file in no module governs nothing.
	if _, err := governed([]string{"docs/.importvet.yaml"}, targets[1:]); err == nil {
		t.Error("a rule file outside every module passed")
	}
}
