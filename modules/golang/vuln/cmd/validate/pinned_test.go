// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// What a check reads of a pin is the same whether YAML or Go holds it: each
// version once, in order, of its own ecosystem alone.
func TestPinned(t *testing.T) {
	const (
		cargo, wolfi = "pkg:cargo/taplo-cli", "pkg:apk/wolfi/nodejs-26"
		yamls        = "A: 0.10.0 # pin: " + cargo + "\nB: 0.9.3 # pin: " + cargo + "\n" +
			"C: 0.10.0 # pin: " + cargo + "\nD: " + pinnedNode + " # pin: " + wolfi + "\n" +
			"E: " + nextNode + " # pin: pkg:apk/alpine/nodejs-26\n"
		source = "package a\n\nconst (\n\ta = \"0.10.0\" // pin: " + cargo + "\n" +
			"\tb = \"0.9.3\" // pin: " + cargo + "\n\tc = \"0.10.0\" // pin: " + cargo + "\n" +
			"\td = \"" + pinnedNode + "\" // pin: " + wolfi + "\n" +
			"\te = \"" + nextNode + "\" // pin: pkg:apk/alpine/nodejs-26\n)\n"
	)

	for file, contents := range map[string]string{"env.yaml": yamls, "pinned.go": source} {
		pins, err := marker.Read(file, contents)
		if err != nil {
			t.Fatal(err)
		}

		crates := []pinnedCrate{{taplo, taploVersion}, {taplo, "0.9.3"}}
		if got := pinnedCrates(pins); !slices.Equal(got, crates) {
			t.Errorf("pinnedCrates of %s = %v, want %v", file, got, crates)
		}

		packages := []osv.Package{{Ecosystem: osv.Wolfi, Name: "nodejs-26", Version: pinnedNode}}
		if got := wolfiPackages(pins); !slices.Equal(got, packages) {
			t.Errorf("wolfiPackages of %s = %v, want %v", file, got, packages)
		}
	}
}

func TestPinFiles(t *testing.T) {
	const first, second = "a.yaml", "b.yaml"

	pins := []marker.Pin{
		{File: second, Line: 1}, {File: first, Line: 1}, {File: second, Line: 2},
	}

	if got, want := pinFiles(pins), []string{first, second}; !slices.Equal(got, want) {
		t.Errorf("pinFiles = %v, want %v", got, want)
	}
}
