// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestHolding(t *testing.T) {
	t.Parallel()

	mains := []string{"tools/git/cmd/transform", "tools/format"}

	if i, err := holding(mains, "tools/format/.dagger"); err != nil || i != 1 {
		t.Errorf("holding = %d, %v, want 1", i, err)
	}

	if _, err := holding(mains, "tools/git/.dagger"); err == nil {
		t.Error("holding found a main package that does not hold the module")
	}
}
