// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

// TestLockPackages checks that every installed version is listed once, by its
// real name where it is aliased or nested, and the root and links are not.
func TestLockPackages(t *testing.T) {
	lock := `{"lockfileVersion": 3, "packages": {
  "": {"dependencies": {"a": "1.0.0"}},
  "node_modules/a": {"version": "1.0.0"},
  "node_modules/a/node_modules/katex": {"version": "0.16.47"},
  "node_modules/b/node_modules/katex": {"version": "0.16.47"},
  "node_modules/@scope/c": {"version": "2.0.0"},
  "node_modules/alias": {"name": "real", "version": "3.0.0"},
  "node_modules/local": {"resolved": "../local", "link": true}
}}`

	got, err := lockPackages([]byte(lock))
	if err != nil {
		t.Fatal(err)
	}

	npm := func(name, version string) osv.Package {
		return osv.Package{Ecosystem: osv.Npm, Name: name, Version: version}
	}

	want := []osv.Package{
		npm("@scope/c", "2.0.0"), npm("a", "1.0.0"), npm("katex", "0.16.47"), npm("real", "3.0.0"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("lockPackages = %v, want %v", got, want)
	}

	if _, err := lockPackages([]byte("{")); err == nil {
		t.Error("lockPackages of a broken lock succeeded")
	}
}

// A lock of a version that is not known is refused by its version, though its
// packages look the same.
func TestLockPackagesVersion(t *testing.T) {
	const packages = `"packages": {"node_modules/a": {"version": "1.0.0"}}}`

	for _, version := range []string{"2", "3"} {
		got, err := lockPackages([]byte(`{"lockfileVersion": ` + version + `, ` + packages))
		if err != nil || len(got) != 1 {
			t.Errorf("lockPackages of version %s = %v, %v; want one package", version, got, err)
		}
	}

	for _, version := range []string{"1", "4"} {
		_, err := lockPackages([]byte(`{"lockfileVersion": ` + version + `, ` + packages))
		if err == nil || !strings.Contains(err.Error(), "version "+version+", and only [2 3]") {
			t.Errorf("lockPackages of version %s = %v, want an error naming it and those known",
				version, err)
		}
	}
}

// TestOverrides checks that a fix becomes an override of the vulnerable
// version alone, which parseOverrides reads back, and that a key without a
// version, which would replace every version, is refused.
func TestOverrides(t *testing.T) {
	got := overridesOf(map[osv.Package]string{
		{Ecosystem: osv.Npm, Name: "katex", Version: "0.16.47"}:  "0.18.2",
		{Ecosystem: osv.Npm, Name: "@scope/c", Version: "2.0.0"}: "2.0.1",
	})

	want := map[string]string{"katex@0.16.47": "0.18.2", "@scope/c@2.0.0": "2.0.1"}
	if !maps.Equal(got, want) {
		t.Errorf("overridesOf = %v, want %v", got, want)
	}

	read, err := parseOverrides([]byte(`{"katex@0.16.47": "0.18.2", "@scope/c@2.0.0": "2.0.1"}`))
	if err != nil || !maps.Equal(read, want) {
		t.Errorf("parseOverrides = %v, %v, want %v", read, err, want)
	}

	for _, bad := range []string{
		`{"katex": "0.18.2"}`, `{"@scope/c": "2.0.1"}`, `{"katex@0.16.47": ""}`, `[`,
		`{"katex@": "0.18.2"}`,
	} {
		if got, err := parseOverrides([]byte(bad)); err == nil {
			t.Errorf("parseOverrides(%s) = %v, want an error", bad, got)
		}
	}
}
