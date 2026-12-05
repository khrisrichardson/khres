// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package daggername

import "testing"

// A module's main object is its name in Pascal case, as Dagger derives it.
func TestMainObject(t *testing.T) {
	for name, want := range map[string]string{
		"my-module":       "MyModule",
		"with-two-dashes": "WithTwoDashes",
		"single":          "Single",
		"k8s-1":           "K8S1",
	} {
		if got := MainObject(name); got != want {
			t.Errorf("MainObject(%q) = %q, want %q", name, got, want)
		}
	}
}
