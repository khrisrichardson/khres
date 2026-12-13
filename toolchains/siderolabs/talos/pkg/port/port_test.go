// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package port

import (
	"slices"
	"strings"
	"testing"
)

// file joins lines, so no line of this file opens with the mark itself.
func file(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// Parse reads the release and each Talos file listed below the mark, up to the
// first line that is not one.
func TestParse(t *testing.T) {
	p, ok, err := Parse("a.go", file(
		"// License.",
		"//",
		Marker+"@v1.14.7",
		"// internal/a.go",
		"// internal/b/c.go",
		"",
		"// internal/not-listed.go",
		"package main",
	))
	if err != nil || !ok {
		t.Fatalf("Parse = %v, %v", ok, err)
	}

	sources := []string{"internal/a.go", "internal/b/c.go"}
	if p.Reviewed != "v1.14.7" || !slices.Equal(p.Sources, sources) {
		t.Errorf("Parse = %+v", p)
	}

	if _, ok, err := Parse("b.go", file("package main")); ok || err != nil {
		t.Errorf("Parse of an unmarked file = %v, %v", ok, err)
	}
}

// A mark without a release, without a file, or a second mark, is an error.
func TestParseErrors(t *testing.T) {
	for name, code := range map[string]string{
		"no release": file(Marker, "// internal/a.go"),
		"no file":    file(Marker+"@v1.14.7", "package main"),
		"two marks":  file(Marker+"@v1.14.7", "// a.go", Marker+"@v1.14.6", "// b.go"),
	} {
		if _, _, err := Parse("a.go", code); err == nil {
			t.Errorf("%s: Parse succeeded", name)
		}
	}
}
