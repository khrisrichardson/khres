// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

func TestDivergent(t *testing.T) {
	const (
		git   = "${https://packages.wolfi.dev/os?name=git}"
		talos = "${https://github.com/siderolabs/talos.git}"
	)

	lines := map[string]string{
		secondFile: "PACKAGES_WOLFI_DEV_OS_NAME_GIT: 2.56.1-r3 # kpt-set: " + git,
		firstFile:  "PACKAGES_WOLFI_DEV_OS_NAME_GIT: 2.56.1-r4 # kpt-set: " + git,
		"c.yaml":   "PACKAGES_WOLFI_DEV_OS_NAME_GIT: 2.56.1-r3 # kpt-set: " + git,
		"d.yaml": "image: ghcr.io/siderolabs/talos:v1.14.7 # kpt-set: " +
			"ghcr.io/siderolabs/talos:" + talos,
		"e.yaml": "TALOS: v1.14.7 # kpt-set: " + talos,
	}

	var pins []khrespins.Pin

	for _, file := range slices.Sorted(maps.Keys(lines)) {
		ps, ok := khrespins.Parse(lines[file])
		if !ok {
			t.Fatalf("%s is not a pin", file)
		}

		for i := range ps {
			ps[i].File = file
		}

		pins = append(pins, ps...)
	}

	const again = ", one of 2 values; resolve it again"

	want := []finding{
		{file: secondFile, message: git + " writes 2.56.1-r3 in a.yaml, c.yaml" + again},
		{file: firstFile, message: git + " writes 2.56.1-r4 in b.yaml" + again},
	}
	if got := divergent(pins); !slices.Equal(got, want) {
		t.Errorf("divergent = %q, want %q", got, want)
	}
}
