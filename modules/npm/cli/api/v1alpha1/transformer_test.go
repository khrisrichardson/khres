// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/npm/cli/api/v1alpha1"
)

func TestNameFromURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.npmjs.com/package/markdownlint-cli2":     pkgName,
		"https://www.npmjs.com/package/@scope/name":           "@scope/name",
		"https://www.npmjs.com/package/markdownlint-cli2/":    pkgName,
		"https://www.npmjs.com/markdownlint-cli2":             "",
		"https://registry.npmjs.org/package/markdownlint-cli": "",
	} {
		got, err := v1alpha1.NameFromURL(raw)
		if want == "" {
			if err == nil {
				t.Errorf("NameFromURL(%q) = %q, want an error", raw, got)
			}

			continue
		}

		if err != nil || got != want {
			t.Errorf("NameFromURL(%q) = %q, %v, want %q", raw, got, err, want)
		}
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		pkgName:        true,
		"@scope/name":  true,
		"lodash.merge": true,
		"Uppercase":    false,
		"@scope":       false,
		"@/name":       false,
		".hidden":      false,
		"with space":   false,
		"":             false,
	} {
		if got := v1alpha1.ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}
