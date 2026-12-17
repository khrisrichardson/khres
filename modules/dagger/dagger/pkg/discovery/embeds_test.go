// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discovery

import (
	"slices"
	"testing"
)

// A //go:embed names its patterns bare or as Go strings, relative to its
// package, and a pattern may name a directory.
func TestEmbeds(t *testing.T) {
	contents := "package main\n\n//go:embed env.yaml\nvar env string\n\n" +
		"//go:embed templates \"a b.txt\" `c\\d` all:_hidden\nvar fs embed.FS\n\n" +
		"// go:embed not-a-directive\n//go:embedded neither\n"

	got, err := embeds("m/cmd/x/main.go", contents)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"m/cmd/x/env.yaml", "m/cmd/x/env.yaml/**",
		"m/cmd/x/templates", "m/cmd/x/templates/**",
		"m/cmd/x/a b.txt", "m/cmd/x/a b.txt/**",
		`m/cmd/x/c\d`, `m/cmd/x/c\d/**`,
		"m/cmd/x/_hidden", "m/cmd/x/_hidden/**",
	}
	if !slices.Equal(got, want) {
		t.Errorf("embeds = %q, want %q", got, want)
	}

	if _, err := embeds("x.go", "//go:embed \"open\n"); err == nil {
		t.Error("an unterminated string passed")
	}
}
