// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"maps"
	"strings"
	"testing"
)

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

// A file that is not Go fails with what to write in its place, whatever it pins.
func TestMarkedNpmPinsNotGo(t *testing.T) {
	const (
		name = "env.yaml"
		pin  = "CLI: 0.67.2 # pin: pkg:npm/dprint\n"
	)

	got, err := markedNpmPins(name, pin)
	if !errors.Is(err, errNotGo) {
		t.Fatalf("markedNpmPins = %q, %v; want errNotGo", got, err)
	}

	for _, says := range []string{name, "pinned.go", "// pin: pkg:npm/<name>"} {
		if !strings.Contains(err.Error(), says) {
			t.Errorf("the error lacks %q: %v", says, err)
		}
	}
}
