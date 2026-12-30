// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"
)

const (
	// prettier is the package an npm tool's lock installs at its root that the
	// tests name.
	prettier = "prettier"
	// ghsa1 and ghsa2 are vulnerability IDs the npm tests name.
	ghsa1 = "GHSA-1"
	ghsa2 = "GHSA-2"
)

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

	npm := judgedLocks{found: []lockFinding{{kind: npmKind, owner: prettier, id: ghsa1}}}
	crates := judgedLocks{found: []lockFinding{{kind: crateKind, owner: prettier, id: ghsa2}}}

	// While a package that some npm tool locks was not judged, either may still hold.
	unjudged := npm
	unjudged.unasked = []string{lockedNpm}

	changed, err := prune(doc, nil, map[lockKind]judgedLocks{npmKind: unjudged, crateKind: crates})
	if err != nil || changed {
		t.Fatalf("prune with a package not judged = %v, %v; want no change", changed, err)
	}

	changed, err = prune(doc, nil, map[lockKind]judgedLocks{npmKind: npm, crateKind: crates})
	if err != nil || !changed {
		t.Fatalf("prune = %v, %v; want a change", changed, err)
	}

	if got := statementIDs(doc); !slices.Equal(got, []string{ghsa1 + " " + product}) {
		t.Errorf("prune left %v, want only %s of %s", got, ghsa1, product)
	}
}
