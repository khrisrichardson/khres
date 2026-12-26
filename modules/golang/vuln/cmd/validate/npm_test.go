// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

const (
	// prettier is the package an npm tool's lock installs at its root that the
	// tests name.
	prettier = "prettier"
	// ghsa1 and ghsa2 are vulnerability IDs the npm tests name.
	ghsa1 = "GHSA-1"
	ghsa2 = "GHSA-2"
)

// npmPackages reads each package the lock resolves from a registry, once, named
// by its path after the last node_modules/, scoped or nested, and leaves out
// the root, a link, and one resolved elsewhere.
func TestNpmPackages(t *testing.T) {
	const lock = `{"lockfileVersion": 3, "packages": {
		"": {"dependencies": {"prettier": "3.10.2"}},
		"node_modules/prettier": {"version": "3.10.2",
			"resolved": "https://registry.npmjs.org/prettier/-/prettier-3.10.2.tgz"},
		"node_modules/@scope/pkg": {"version": "1.0.0",
			"resolved": "https://registry.npmjs.org/@scope/pkg/-/pkg-1.0.0.tgz"},
		"node_modules/a/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/b/node_modules/katex": {"version": "0.16.47",
			"resolved": "https://registry.npmjs.org/katex/-/katex-0.16.47.tgz"},
		"node_modules/local": {"version": "1.0.0", "link": true, "resolved": "../local"},
		"node_modules/git": {"version": "1.0.0", "resolved": "git+https://example.com/git.git"}
	}}`

	got, err := npmPackages([]byte(lock))
	if err != nil {
		t.Fatal(err)
	}

	pkg := func(name, version string) osv.Package {
		return osv.Package{Ecosystem: osv.Npm, Name: name, Version: version}
	}

	want := []osv.Package{
		pkg("@scope/pkg", "1.0.0"), pkg("katex", "0.16.47"), pkg("prettier", "3.10.2"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("npmPackages = %+v, want %+v", got, want)
	}
}

// npmPackages refuses a lock of a version it does not know by its version, though
// its packages look the same.
func TestNpmPackages_Version(t *testing.T) {
	const packages = `"packages": {"node_modules/a": {"version": "1.0.0"}}}`

	for _, version := range []string{"2", "3"} {
		got, err := npmPackages([]byte(`{"lockfileVersion": ` + version + `, ` + packages))
		if err != nil || len(got) != 1 {
			t.Errorf("npmPackages of version %s = %+v, %v; want one package", version, got, err)
		}
	}

	for _, version := range []string{"1", "4"} {
		_, err := npmPackages([]byte(`{"lockfileVersion": ` + version + `, ` + packages))
		if err == nil || !strings.Contains(err.Error(), "version "+version+", and only [2 3]") {
			t.Errorf("npmPackages of version %s = %v, want an error naming it and those known",
				version, err)
		}
	}
}

// npmPackages names a package as the lock's own fields do: an alias by its name,
// not its directory's, and one with no registry URL, bundled in another or
// resolved from a mirror, like any other.
func TestNpmPackages_Fields(t *testing.T) {
	const locked = "real"

	for name, tt := range map[string]struct {
		entry string
		// want is the package looked up, or empty when none is.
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
		got, err := npmPackages([]byte(`{"lockfileVersion": 3, "packages": {` + tt.entry + `}}`))
		if err != nil {
			t.Fatal(err)
		}

		var want []osv.Package
		if tt.want != "" {
			want = []osv.Package{{Ecosystem: osv.Npm, Name: tt.want, Version: "1.0.0"}}
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s: npmPackages = %+v, want %+v", name, got, want)
		}
	}
}

// lockVerdict on npm findings names the tool by its lock's directory and says
// how its lock takes the fix, and ignores a crate's entry.
func TestLockVerdict_Npm(t *testing.T) {
	f := lockFinding{kind: npmKind, owner: prettier, id: ghsa1, dependency: "katex 0.16.47"}
	crate := accepted{Crate: prettier, IDs: []string{ghsa1}, Reason: why}

	err := described(lockVerdict(npmKind, []lockFinding{f}, []accepted{crate},
		"run the overrides generator"))
	for _, want := range []string{
		"npm " + prettier, ghsa1 + " in katex 0.16.47", "overrides generator",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("lockVerdict = %v, want it to mention %q", err, want)
		}
	}

	npm := accepted{Npm: prettier, IDs: []string{ghsa1}, Reason: why}
	if err = described(lockVerdict(npmKind, []lockFinding{f}, []accepted{npm}, "")); err != nil {
		t.Errorf("lockVerdict with the ID accepted = %v, want nil", err)
	}
}

// npmRoots names each package a lock installs at its root, sorted, and fails
// on a lock that installs none.
func TestNpmRoots(t *testing.T) {
	got, err := npmRoots([]byte(`{"packages": {"": {"dependencies": {"b": "1", "a": "2"}}}}`))
	if err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("npmRoots = %v, %v; want [a b]", got, err)
	}

	if _, err = npmRoots([]byte(`{"packages": {"": {}}}`)); err == nil {
		t.Error("npmRoots of a lock with no root package = nil, want an error")
	}
}

// prune drops an npm tool's ID its lock no longer has, and keeps one it has,
// without mistaking a crate's finding for the tool's.
func TestPrune_Npm(t *testing.T) {
	product := npmKind.product(prettier)
	doc := document(statement(ghsa1, product), statement(ghsa2, product))

	changed, err := prune(doc, nil, []lockFinding{
		{kind: npmKind, owner: prettier, id: ghsa1},
		{kind: crateKind, owner: prettier, id: ghsa2},
	})
	if err != nil || !changed {
		t.Fatalf("prune = %v, %v; want a change", changed, err)
	}

	if got := statementIDs(doc); !slices.Equal(got, []string{ghsa1 + " " + product}) {
		t.Errorf("prune left %v, want only %s of %s", got, ghsa1, product)
	}
}
