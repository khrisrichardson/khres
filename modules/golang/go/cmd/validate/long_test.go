// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestLong(t *testing.T) {
	marked := map[string]bool{
		"model_test.go":                true,
		"reconcile/model_test.go":      true,
		"reconcile/reconcile_test.go":  false,
		"reconcile/other_test.go":      true,
		"quick/quick_test.go":          false,
		"lint/testdata/src/a_test.go":  true,
		"nested/inner/slow_test.go":    true,
		"nestedsibling/slow_test.go":   true,
		"deep/testdata/x/y/a_test.go":  true,
		"nested/inner/more/as_test.go": true,
	}
	mods := []string{"go.mod", "nested/go.mod"}
	got := long(marked, mods)

	want := []string{".", "./nestedsibling", "./reconcile"}
	if !slices.Equal(got, want) {
		t.Errorf("long = %q, want %q", got, want)
	}
}

func TestLongNone(t *testing.T) {
	if got := long(map[string]bool{"a/a_test.go": false}, nil); len(got) != 0 {
		t.Errorf("long = %q, want none", got)
	}
}
