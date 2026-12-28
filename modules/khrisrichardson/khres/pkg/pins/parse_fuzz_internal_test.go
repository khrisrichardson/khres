// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// FuzzParse checks that a pin line read as pins renders back to its value:
// each setter's pinned value, put back in the template, is the value the line
// holds.
func FuzzParse(f *testing.F) {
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
		pins, ok := Parse(line)
		if !ok {
			return
		}

		values := map[string]string{}
		for _, p := range pins {
			values[p.Setter] = p.pinned
		}

		for _, p := range pins {
			if got, ok := setters.Render(p.Template, values); !ok || got != p.Value {
				t.Errorf("Parse(%q): %s renders %q, %v; want %q", line, p.Template, got, ok, p.Value)
			}
		}
	})
}
