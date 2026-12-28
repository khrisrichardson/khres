// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"strings"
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

// The npm packages of a pinned.go are those its markers name, scope and all.
func TestMarkedNpmPins(t *testing.T) {
	const (
		name     = "pinned.go"
		head     = "package main\n\nconst (\n"
		cli      = "\tcliPin = \"0.67.2\" // pin: pkg:npm/dprint\n"
		scoped   = "\ttomlPin = \"0.11.3\" // pin: pkg:npm/@dprint/toml\n"
		ofWolfi  = "\tgitPin = \"2.52.0-r0\" // pin: pkg:apk/wolfi/git\n"
		again    = "\totherPin = \"0.67.1\" // pin: pkg:npm/dprint\n"
		unparsed = "\tbadPin = \"1\" // pin: npm/dprint\n"
	)

	got, err := markedNpmPins(name, head+cli+scoped+ofWolfi+")\n")

	want := map[string]string{"dprint": "0.67.2", "@dprint/toml": "0.11.3"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("markedNpmPins = %q, %v; want %q, without the Wolfi pin", got, err, want)
	}

	for says, lines := range map[string]string{
		"pinned twice": cli + again, errNoNpmPins.Error(): ofWolfi, name + ": ": unparsed,
	} {
		if got, err := markedNpmPins(name, head+lines+")\n"); err == nil ||
			!strings.Contains(err.Error(), says) {
			t.Errorf("markedNpmPins(%q) = %q, %v; want an error with %q", lines, got, err, says)
		}
	}
}
