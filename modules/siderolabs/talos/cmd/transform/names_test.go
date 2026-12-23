// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// Each document gets what kustomize needs to load it, and comes back as it was
// written, the one that sets a node's role, which has no kind, too.
func TestNames(t *testing.T) {
	for _, c := range []struct {
		name, written, named string
	}{
		{
			"a role",
			"version: v1alpha1\nmachine:\n  type: worker\n",
			"version: v1alpha1\nmachine:\n  type: worker\n" +
				"apiVersion: v1alpha1\nkind: v1alpha1\nmetadata:\n  name: v1alpha1\n",
		},
		{
			"a named document",
			"apiVersion: v1alpha1\nkind: LinkConfig\nname: enp1s0\nmtu: 9000\n",
			"apiVersion: v1alpha1\nkind: LinkConfig\nname: enp1s0\nmtu: 9000\n" +
				"metadata:\n  name: LinkConfig.enp1s0\n",
		},
		{
			"a named document with a version of its own",
			"apiVersion: v1alpha1\nkind: LinkConfig\nname: enp1s0\nmtu: 9000\nversion: a\n",
			"apiVersion: v1alpha1\nkind: LinkConfig\nname: enp1s0\nmtu: 9000\nversion: a\n" +
				"metadata:\n  name: LinkConfig.enp1s0\n",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			named, err := mapDocuments(c.written, addName)
			if err != nil {
				t.Fatal(err)
			}

			if named != c.named {
				t.Errorf("addName gives\n%s\nwant\n%s", named, c.named)
			}

			stripped, err := stripNames(named)
			if err != nil {
				t.Fatal(err)
			}

			if stripped != c.written {
				t.Errorf("stripNames gives\n%s\nwant\n%s", stripped, c.written)
			}
		})
	}
}

// kustomize sorts every key, and a role document's version comes first again.
func TestStripNamesOrder(t *testing.T) {
	const built = "apiVersion: v1alpha1\nkind: v1alpha1\nmachine:\n  type: worker\n" +
		"metadata:\n  name: v1alpha1\nversion: v1alpha1\n"

	got, err := stripNames(built)
	if err != nil {
		t.Fatal(err)
	}

	if want := "version: v1alpha1\nmachine:\n  type: worker\n"; got != want {
		t.Errorf("stripNames gives\n%s\nwant\n%s", got, want)
	}
}

// A document with no kind is refused unless it is a v1alpha1 one.
func TestNamesRefusesNoKind(t *testing.T) {
	for _, contents := range []string{"machine:\n  type: worker\n", "version: v2\n"} {
		if _, err := mapDocuments(contents, addName); err == nil ||
			!strings.Contains(err.Error(), "no kind") {
			t.Errorf("addName(%q) = %v, want an error that it has no kind", contents, err)
		}
	}
}
