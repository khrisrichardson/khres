// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/setters"
)

// FuzzParsePins checks that a pin line read as pins renders back to its value:
// each setter's pinned value, put back in the template, is the value the line
// holds.
func FuzzParsePins(f *testing.F) {
	for _, line := range []string{
		"version: v1.37.4 # kpt-set: ${https://github.com/kubernetes/kubernetes.git}",
		"uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # kpt-set: " +
			"actions/checkout@${https://github.com/actions/checkout.git?ref/hash/string}",
		"PACKAGES_WOLFI_DEV_OS_NAME_RUST_1_100: 1.100.1-r1 # kpt-set: " +
			"${https://packages.wolfi.dev/os?name=rust-1.100}",
		"  - image: ghcr.io/siderolabs/installer:v1.0.0 # kpt-set: " +
			"ghcr.io/siderolabs/installer:${https://github.com/siderolabs/talos.git}",
		"DAGGER_TOML: v1.0.0-beta.32 # kpt-set: ${dagger.toml}",
	} {
		f.Add(line)
	}

	f.Fuzz(func(t *testing.T, line string) {
		pins, ok := ParsePins(line)
		if !ok {
			return
		}

		values := map[string]string{}
		for _, p := range pins {
			values[p.Setter] = p.pinned
		}

		for _, p := range pins {
			if got, ok := setters.Render(p.Template, values); !ok || got != p.Value {
				t.Errorf("ParsePins(%q): %s renders %q, %v; want %q", line, p.Template, got, ok, p.Value)
			}
		}
	})
}

// FuzzRegions checks that a line added inside a region changes that region's
// content and nothing of the text around it, which is what lets a generator
// own a region of a file another owns the rest of.
func FuzzRegions(f *testing.F) {
	for _, contents := range []string{
		"# m\n\nProse.\n\n<!-- BEGIN t -->\n| a |\n<!-- END t -->\n",
		"<!-- BEGIN one -->\n1\n<!-- END one -->\ntext\n<!-- BEGIN two -->\n<!-- END two -->\n",
	} {
		f.Add(contents, "| b |")
	}

	f.Fuzz(func(t *testing.T, contents, line string) {
		masked, err := Regions().Mask(contents)
		if err != nil || len(masked.Values) == 0 ||
			strings.Contains(line, "\n") || marker.MatchString(line) {
			return
		}

		// The first BEGIN marker opens the first region the mask finds.
		var b strings.Builder

		added := false

		for l := range strings.Lines(contents) {
			b.WriteString(l)

			m := marker.FindStringSubmatch(strings.TrimRight(l, "\n"))
			if !added && len(m) == 3 && m[1] == "BEGIN" {
				b.WriteString(line + "\n")

				added = true
			}
		}

		again, err := Regions().Mask(b.String())
		if err != nil {
			t.Fatalf("Mask(%q) = %v after adding %q to a region", b.String(), err, line)
		}

		if again.Text != masked.Text {
			t.Errorf("adding %q to a region of %q changed the text around it", line, contents)
		}

		if want := line + "\n" + masked.Values[0].Content; again.Values[0].Content != want {
			t.Errorf("region %s = %q after adding %q, want %q",
				masked.Values[0].Name, again.Values[0].Content, line, want)
		}
	})
}
