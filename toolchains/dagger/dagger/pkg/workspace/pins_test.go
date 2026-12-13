// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"
)

// pinnedVersion is the version the pins in these tests hold.
const pinnedVersion = "1.2.3"

func TestParsePins(t *testing.T) {
	const (
		checkout  = "https://github.com/actions/checkout.git?ref/hash/string"
		image     = "image"
		alpine    = "docker.io/alpine?name:tag@digest"
		alpineRef = "docker.io/alpine:3@sha256:00"
		installer = "f.dev/installer/abc:v1.14.7"
		twoSetter = "f.dev/installer/${schematic.yaml}:${t.git}"
	)

	tests := map[string][]Pin{
		"KEY: 1.2.3 # kpt-set: ${https://crates.io/crates/taplo-cli}": {{
			Key: "KEY", Value: pinnedVersion, Template: "${https://crates.io/crates/taplo-cli}",
			Setter: "https://crates.io/crates/taplo-cli", pinned: pinnedVersion,
		}},
		"    - uses: actions/checkout@abc # kpt-set: actions/checkout@${" + checkout + "}": {{
			Key: "uses", Value: "actions/checkout@abc", Template: "actions/checkout@${" + checkout + "}",
			Setter: checkout, pinned: "abc",
		}},
		"  image: " + alpineRef + " # kpt-set: ${" + alpine + "}": {{
			Key: image, Value: alpineRef, Template: "${" + alpine + "}", Setter: alpine, pinned: alpineRef,
		}},
		// A quoted value is read as YAML reads it, as setters.Write reads it.
		`KEY: "1.2.3" # kpt-set: ${https://crates.io/crates/taplo-cli}`: {{
			Key: "KEY", Value: pinnedVersion, Template: "${https://crates.io/crates/taplo-cli}",
			Setter: "https://crates.io/crates/taplo-cli", pinned: pinnedVersion,
		}},
		// Two setters, each read from the value as apply-setters reads the one it is
		// not given.
		"  image: " + installer + " # kpt-set: " + twoSetter: {
			{Key: image, Value: installer, Template: twoSetter, Setter: schematicYAML, pinned: "abc"},
			{Key: image, Value: installer, Template: twoSetter, Setter: "t.git", pinned: "v1.14.7"},
		},
	}
	for line, want := range tests {
		got, ok := ParsePins(line)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("ParsePins(%q) = %+v, %v; want %+v", line, got, ok, want)
		}
	}

	for _, line := range []string{
		"KEY: 1 # kpt-set: no setter here",
		// The value is not what the template writes: a pin read wrong is worse than
		// one not read.
		"KEY: other@abc # kpt-set: actions/checkout@${x}",
		// A setter that writes nothing.
		"KEY: v@ # kpt-set: v@${x}",
		// One setter, two values.
		"KEY: a-b # kpt-set: ${x}-${x}",
		// A key with no scalar value.
		"KEY: [a] # kpt-set: ${x}",
		// A comment that is not a setter comment.
		"KEY: a # kpt-set ${x}",
	} {
		if _, ok := ParsePins(line); ok {
			t.Errorf("ParsePins(%q) read a line that is not a pin", line)
		}
	}
}

// A pin's tag is what its setter writes, without a digest or commit after @.
func TestTag(t *testing.T) {
	for line, want := range map[string]string{
		"image: x.dev/a:v1.14.7@sha256:cf23 # kpt-set: x.dev/a:${x.dev/a}": "v1.14.7",
		"version: 1.27.4-r0 # kpt-set: ${go}":                              "1.27.4-r0",
	} {
		pins, ok := ParsePins(line)
		if !ok || len(pins) != 1 {
			t.Fatalf("ParsePins(%q) = %v, %v", line, pins, ok)
		}

		if got := pins[0].Tag(); got != want {
			t.Errorf("Tag of %q = %q, want %q", line, got, want)
		}
	}
}
