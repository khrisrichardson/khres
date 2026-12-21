// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg/cluster/template"
)

// The fixtures of the patches tests: a typed and a legacy patch, and where
// a template and its patch files are.
const (
	typedPatch  = "apiVersion: v1alpha1\nkind: TimeSyncConfig\nenabled: true\n"
	legacyPatch = "machine:\n  time:\n    disabled: false\n"
	clusterPath = "clusters/one/cluster.yaml"
	typedFile   = "clusters/one/typed.yaml"
	legacyFile  = "clusters/one/legacy.yaml"
)

// inline returns contents as an inline patch's YAML.
func inline(t *testing.T, contents string) yaml.Node {
	t.Helper()

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &doc); err != nil {
		t.Fatal(err)
	}

	return *doc.Content[0]
}

// files reads from contents by path, and fails for any other path.
func files(contents map[string]string) func(string) (string, error) {
	return func(file string) (string, error) {
		c, ok := contents[file]
		if !ok {
			return "", fmt.Errorf("no file %s", file)
		}

		return c, nil
	}
}

func TestTypedPatches(t *testing.T) {
	tmpl := &template.Template{
		Cluster:      []template.Patch{{Name: "typed", File: "typed.yaml"}},
		ControlPlane: []template.Patch{{Name: "legacy", File: "legacy.yaml"}},
		Workers: []template.Patch{
			{Name: "inline-typed", Inline: inline(t, typedPatch)},
			{Name: "inline-legacy", Inline: inline(t, legacyPatch)},
		},
	}

	examined, found, err := typedPatches(clusterPath, tmpl,
		files(map[string]string{typedFile: typedPatch, legacyFile: legacyPatch}))
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{clusterPath, typedFile, legacyFile}; !slices.Equal(examined, want) {
		t.Errorf("examined %v, want %v", examined, want)
	}

	if len(found) != 2 {
		t.Fatalf("found %v, want the two legacy patches", found)
	}

	if f := found[0]; f.file != legacyFile || f.rule != rulePatchNotTyped {
		t.Errorf("found %+v, want %s at %s", f, rulePatchNotTyped, legacyFile)
	}

	const inlineLegacy = `inline patch "inline-legacy" document 1 is a legacy v1alpha1 patch`
	if f := found[1]; f.file != clusterPath || f.rule != rulePatchNotTyped ||
		!strings.HasPrefix(f.message, inlineLegacy) {
		t.Errorf("found %+v, want %q at %s", f, inlineLegacy, clusterPath)
	}
}

// A patch file that cannot be read leaves the check unable to judge it.
func TestTypedPatchesUnreadable(t *testing.T) {
	tmpl := &template.Template{Cluster: []template.Patch{{Name: "gone", File: "gone.yaml"}}}

	_, _, err := typedPatches(clusterPath, tmpl, func(string) (string, error) {
		return "", errors.New("unreadable")
	})
	if err == nil {
		t.Error("typedPatches with an unreadable patch: no error")
	}
}
