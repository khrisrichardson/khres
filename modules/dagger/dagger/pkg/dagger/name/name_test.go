// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package name_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/name"
)

// A module's main object is its name in Pascal case, as Dagger derives it.
func TestMainObject(t *testing.T) {
	for module, want := range map[string]string{
		"my-module":       "MyModule",
		"with-two-dashes": "WithTwoDashes",
		"single":          "Single",
		"k8s-1":           "K8S1",
	} {
		if got := name.MainObject(module); got != want {
			t.Errorf("MainObject(%q) = %q, want %q", module, got, want)
		}
	}
}
