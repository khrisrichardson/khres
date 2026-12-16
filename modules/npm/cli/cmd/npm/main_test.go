// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"testing"
)

func TestParseNpmPins(t *testing.T) {
	env := `# The CLI, and a rule it loads.
CLI: 0.24.2 # kpt-set: ${https://www.npmjs.com/package/markdownlint-cli2}
RULE: 5.1.4 # kpt-set: ${https://www.npmjs.com/package/markdownlint-rule-relative-links}
SCOPED: 1.0.0 # kpt-set: ${https://www.npmjs.com/package/@scope/name}
NAME: "@scope/name" # kpt-set: ${https://www.npmjs.com/package/@scope/name?name}
MAJOR: name@1 # kpt-set: name@${https://www.npmjs.com/package/name?semver/major}
GIT: 2.56.1-r3 # kpt-set: ${https://packages.wolfi.dev/os?name=git}
`
	got, err := parseNpmPins([]byte(env))

	want := map[string]string{
		"markdownlint-cli2":                "0.24.2",
		"markdownlint-rule-relative-links": "5.1.4",
		"@scope/name":                      "1.0.0",
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("parseNpmPins = %q, %v; want %q, without the Wolfi pin or a query's fact",
			got, err, want)
	}

	for _, bad := range []string{
		"GIT: 2 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
		"A: 1 # kpt-set: no setter here\n",
		"A: 1 # kpt-set: ${https://www.npmjs.com/package/}\n",
		"A: 1 # kpt-set: ${https://www.npmjs.com/package/x}\n" +
			"B: 2 # kpt-set: ${https://www.npmjs.com/package/x}\n",
	} {
		if got, err := parseNpmPins([]byte(bad)); err == nil {
			t.Errorf("parseNpmPins(%q) = %q; want an error", bad, got)
		}
	}
}
