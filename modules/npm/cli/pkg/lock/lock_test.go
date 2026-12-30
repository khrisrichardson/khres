// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package lock_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"
)

// first is the version most of these tests lock a package at.
const first = "1.0.0"

// A lock in an installed package is that package's own, whatever directory it is under.
func TestOwn(t *testing.T) {
	got := lock.Own([]string{
		"b/package-lock.json", "node_modules/x/package-lock.json", "package-lock.json",
		"b/node_modules/x/package-lock.json", "my_node_modules/package-lock.json",
	})

	want := []string{"b/package-lock.json", "my_node_modules/package-lock.json", "package-lock.json"}
	if !slices.Equal(got, want) {
		t.Errorf("Own = %q, want %q", got, want)
	}
}

// Packages reads each package the lock resolves from a registry, once, named by its path
// after the last node_modules/, and leaves out links and Git repositories.
func TestPackages(t *testing.T) {
	const contents = `{"lockfileVersion": 3, "packages": {
		"": {"dependencies": {"prettier": "3.10.2"}},
		"node_modules/prettier": {"version": "3.10.2",
			"resolved": "https://registry.npmjs.org/prettier/-/prettier-3.10.2.tgz"},
		"node_modules/@scope/pkg": {"version": "1.0.0",
			"resolved": "https://registry.npmjs.org/@scope/pkg/-/pkg-1.0.0.tgz"},
		"node_modules/a/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/b/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/katex": {"version": "0.16.9"},
		"node_modules/local": {"version": "1.0.0", "link": true, "resolved": "../local"},
		"node_modules/git": {"version": "1.0.0", "resolved": "git+https://example.com/git.git"}
	}}`

	got, err := lock.Packages([]byte(contents))
	if err != nil {
		t.Fatal(err)
	}

	want := []lock.Package{
		{Name: "@scope/pkg", Version: first},
		{Name: "katex", Version: "0.16.47"},
		{Name: "katex", Version: "0.16.9"},
		{Name: "prettier", Version: "3.10.2"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Packages = %+v, want %+v", got, want)
	}
}

// Packages refuses a lock of a version it does not know by its version, though its packages
// look the same, and what is no lock.
func TestPackages_Version(t *testing.T) {
	const packages = `"packages": {"node_modules/a": {"version": "1.0.0"}}}`

	for _, version := range []string{"2", "3"} {
		got, err := lock.Packages([]byte(`{"lockfileVersion": ` + version + `, ` + packages))
		if err != nil || len(got) != 1 {
			t.Errorf("Packages of version %s = %+v, %v; want one package", version, got, err)
		}
	}

	for _, version := range []string{"1", "4"} {
		_, err := lock.Packages([]byte(`{"lockfileVersion": ` + version + `, ` + packages))
		if err == nil || !strings.Contains(err.Error(), "version "+version+", and only [2 3]") {
			t.Errorf("Packages of version %s = %v, want an error naming it and those known",
				version, err)
		}
	}

	if _, err := lock.Packages([]byte("{")); err == nil {
		t.Error("Packages read what is not JSON")
	}
}

// Packages names a package as the lock's own fields do: an alias by its name, not its
// directory's, and one with no registry URL, bundled in another or resolved from a mirror,
// like any other.
func TestPackages_Fields(t *testing.T) {
	const locked = "real"

	for name, tt := range map[string]struct {
		entry string
		// want is the package locked, or empty when none is.
		want string
	}{
		"an alias": {
			entry: `"node_modules/old": {"name": "@scope/real", "version": "1.0.0",
				"resolved": "https://registry.npmjs.org/@scope/real/-/real-1.0.0.tgz"}`,
			want: "@scope/real",
		},
		"a bundled dependency": {
			entry: `"node_modules/a/node_modules/real": {"version": "1.0.0", "inBundle": true}`,
			want:  locked,
		},
		"a mirror's": {
			entry: `"node_modules/real": {"version": "1.0.0",
				"resolved": "https://npm.example.com/real/-/real-1.0.0.tgz"}`,
			want: locked,
		},
		"one whose URL the lock omits": {
			entry: `"node_modules/real": {"version": "1.0.0", "integrity": "sha512-x"}`, want: locked,
		},
		"a file's": {
			entry: `"node_modules/real": {"version": "1.0.0", "resolved": "file:real-1.0.0.tgz"}`,
		},
		"a workspace's own": {entry: `"packages/real": {"version": "1.0.0"}`},
		"an absent optional peer": {
			entry: `"node_modules/real": {"optional": true, "peer": true}`,
		},
	} {
		got, err := lock.Packages([]byte(`{"lockfileVersion": 3, "packages": {` + tt.entry + `}}`))
		if err != nil {
			t.Fatal(err)
		}

		var want []lock.Package
		if tt.want != "" {
			want = []lock.Package{{Name: tt.want, Version: first}}
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s: Packages = %+v, want %+v", name, got, want)
		}
	}
}
