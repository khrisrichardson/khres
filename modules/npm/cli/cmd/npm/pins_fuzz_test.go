// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// FuzzMarkedNpmPins checks that what it returns can be installed: at least one package,
// each with a name and a version.
func FuzzMarkedNpmPins(f *testing.F) {
	for _, line := range []string{
		"\"0.24.2\" // pin: pkg:npm/markdownlint-cli2",
		"\"1.0.0\" // pin: pkg:npm/@scope/name",
		"\"\" // pin: pkg:npm/name",
		"\" \" // pin: pkg:npm/name",
		"\"1.0.0\" // pin: pkg:npm/",
		"\"2.56.1-r3\" // pin: pkg:apk/wolfi/git",
	} {
		f.Add("package main\n\nconst aPin = " + line + "\n")
	}

	f.Fuzz(func(t *testing.T, source string) {
		pins, err := markedNpmPins("pinned.go", source)
		if err != nil {
			return
		}

		if len(pins) == 0 {
			t.Error("no package, and no error")
		}

		for name, version := range pins {
			if name == "" || strings.TrimSpace(version) == "" {
				t.Errorf("the package %q at %q", name, version)
			}
		}
	})
}
