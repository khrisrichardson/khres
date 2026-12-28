// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
)

// kustomizationWithPatches has a targeted strategic-merge patch, an untargeted
// one, a JSON6902 patch in patches, and one in patchesJson6902.
const kustomizationWithPatches = `resources:
- deployment.yaml
patches:
- path: replicas.yaml
  target:
    kind: Deployment
- path: by-name.yaml
- patch: |-
    - op: replace
      path: /spec/replicas
      value: 2
  target:
    kind: Deployment
    name: web
patchesJson6902:
- path: image.yaml
  target:
    kind: Deployment
    name: web
`

// Only the entries that name a target are returned, each with its field,
// position and line.
func TestTargetedPatches(t *testing.T) {
	got, err := kustomization.TargetedPatches(kustomizationWithPatches)
	if err != nil {
		t.Fatal(err)
	}

	want := []kustomization.Patch{
		{Field: kustomization.PatchesField, Index: 0, Line: 4},
		{Field: kustomization.PatchesField, Index: 2, Line: 8},
		{Field: kustomization.PatchesJSON6902Field, Index: 0, Line: 16},
	}

	if len(got) != len(want) {
		t.Fatalf("patches = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("patch %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A kustomization with no patches, or an empty one, has none.
func TestTargetedPatchesNone(t *testing.T) {
	for _, contents := range []string{"resources:\n- a.yaml\n", ""} {
		got, err := kustomization.TargetedPatches(contents)
		if err != nil || len(got) != 0 {
			t.Errorf("TargetedPatches(%q) = %v, %v, want none", contents, got, err)
		}
	}
}

// Without a patch, the kustomization keeps every other entry.
func TestWithoutPatch(t *testing.T) {
	out, err := kustomization.WithoutPatch(
		kustomizationWithPatches, kustomization.Patch{Field: kustomization.PatchesField, Index: 2},
	)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(out, "/spec/replicas") {
		t.Errorf("the patch is still there:\n%s", out)
	}

	for _, kept := range []string{"deployment.yaml", "replicas.yaml", "by-name.yaml", "image.yaml"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%s is gone:\n%s", kept, out)
		}
	}

	left, err := kustomization.TargetedPatches(out)
	if err != nil || len(left) != 2 {
		t.Errorf("targeted patches left = %v, %v, want two", left, err)
	}
}

// A patch the kustomization does not have is an error, not a copy.
func TestWithoutPatchMissing(t *testing.T) {
	for _, p := range []kustomization.Patch{
		{Field: kustomization.PatchesField, Index: 3},
		{Field: kustomization.PatchesField, Index: -1},
		{Field: "patchesStrategicMerge", Index: 0},
	} {
		if _, err := kustomization.WithoutPatch(kustomizationWithPatches, p); err == nil {
			t.Errorf("WithoutPatch(%+v) = nil error, want one", p)
		}
	}
}
