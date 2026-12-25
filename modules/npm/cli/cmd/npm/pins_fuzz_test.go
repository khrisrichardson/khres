// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// FuzzParseNpmPins checks that what it returns can be installed: at least one package,
// each with a name and a version, and none that a setter's query was read as.
func FuzzParseNpmPins(f *testing.F) {
	for _, env := range []string{
		"CLI: 0.24.2 # kpt-set: ${https://www.npmjs.com/package/markdownlint-cli2}\n",
		"A: 1.0.0 # kpt-set: ${https://www.npmjs.com/package/@scope/name}\n",
		"A: \"\" # kpt-set: ${https://www.npmjs.com/package/name}\n",
		"A: v1.0.0 # kpt-set: v${https://www.npmjs.com/package/name}\n",
		"A: name@1 # kpt-set: name@${https://www.npmjs.com/package/name?semver/major}\n",
		"GIT: 2.56.1-r3 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
	} {
		f.Add(env)
	}

	f.Fuzz(func(t *testing.T, env string) {
		pins, err := parseNpmPins([]byte(env))
		if err != nil {
			return
		}

		if len(pins) == 0 {
			t.Error("no package, and no error")
		}

		for name, version := range pins {
			if name == "" || strings.Contains(name, "?") || strings.TrimSpace(version) == "" {
				t.Errorf("the package %q at %q", name, version)
			}
		}
	})
}
