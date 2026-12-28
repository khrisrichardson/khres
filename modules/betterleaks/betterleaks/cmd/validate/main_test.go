// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestRevision(t *testing.T) {
	for name, tc := range map[string]struct {
		parents []string
		want    string
	}{
		"a root commit": {nil, "h"},
		"a commit":      {[]string{"p"}, "p..h"},
		"a merge":       {[]string{"p", "q"}, "p..h"},
	} {
		if got := revision("h", tc.parents); got != tc.want {
			t.Errorf("%s: revision = %q, want %q", name, got, tc.want)
		}
	}
}

// No scan sends a secret to its provider, whatever the environment asks for.
func TestFlagsSendNothing(t *testing.T) {
	for _, flag := range []string{"--validate=false", "--analyze=false"} {
		if !slices.Contains(flags, flag) {
			t.Errorf("flags = %q lack %s", flags, flag)
		}
	}
}
