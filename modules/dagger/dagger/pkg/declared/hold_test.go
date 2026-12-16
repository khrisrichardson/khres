// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import "testing"

func TestKebab(t *testing.T) {
	for name, want := range map[string]string{
		"Bindings": "bindings", "Crds": "crds", "KustomizeFormat": "kustomize-format", "x": "x",
	} {
		if got := kebab(name); got != want {
			t.Errorf("kebab(%q) = %q, want %q", name, got, want)
		}
	}
}
