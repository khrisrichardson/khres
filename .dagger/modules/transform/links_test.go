// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// A link leads from the README's directory, to a line when there is one.
func TestLinkTo(t *testing.T) {
	for _, tt := range []struct {
		dir, file string
		line      int
		want      string
	}{
		{
			".", "toolchains/kptdev/krm-functions-catalog/cmd/validate/keys.go", 23,
			"[x](toolchains/kptdev/krm-functions-catalog/cmd/validate/keys.go#L23)",
		},
		{
			"toolchains/dagger/dagger", "toolchains/dagger/dagger/cmd/validate", 0,
			"[x](cmd/validate)",
		},
		{"toolchains", "toolchains/anchore/grype/cmd/grype", 0, "[x](anchore/grype/cmd/grype)"},
	} {
		got, err := linkTo(tt.dir, "x", tt.file, tt.line)
		if err != nil || got != tt.want {
			t.Errorf("linkTo(%q, %q, %d) = %q, %v; want %q", tt.dir, tt.file, tt.line, got, err, tt.want)
		}
	}
}
