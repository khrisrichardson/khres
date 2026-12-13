// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestFuzzTargets(t *testing.T) {
	const src = `package p

import "testing"

// FuzzRound checks that a value read back is the value written.
func FuzzRound(f *testing.F) {}

// Fuzzy is not a fuzz target.
func Fuzzy() {}
`

	got, err := fuzzTargets("p/p_test.go", src)
	if err != nil {
		t.Fatal(err)
	}

	want := fuzzTarget{"FuzzRound", "p/p_test.go", 6, "A value read back is the value written."}
	if len(got) != 1 || got[0] != want {
		t.Errorf("fuzzTargets = %+v, want [%+v]", got, want)
	}

	if _, err := fuzzTargets("p/p_test.go",
		"package p\n\n// FuzzX fuzzes.\nfunc FuzzX(f *testing.F) {}\n"); err == nil {
		t.Error("a fuzz target whose doc comment does not say what it checks was accepted")
	}
}
