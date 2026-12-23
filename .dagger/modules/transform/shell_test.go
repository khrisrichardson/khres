// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestBlockScript(t *testing.T) {
	if got, want := blockScript("a/README.md", 2), ".shell-blocks/a/README.md/2.sh"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
