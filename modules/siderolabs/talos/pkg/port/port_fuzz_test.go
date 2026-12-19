// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package port

import (
	"reflect"
	"strings"
	"testing"
)

// FuzzParse checks that Parse returns a port only with its mark, a release and
// at least one Talos file, each one word, and that the mark written back from
// the port reads as the same port.
func FuzzParse(f *testing.F) {
	for _, code := range []string{
		file("// License.", "//", Marker+"@v1.14.7", "// internal/a.go", "// internal/b/c.go", "",
			"// internal/not-listed.go", "package main"),
		file("package main"),
		file(Marker, "// a.go"),
		file(Marker + "@v1.14.7"),
		file(Marker+"@v1.14.7", "// a.go", Marker+"@v1.14.8", "// b.go"),
		Marker + "@v1.14.7\r\n// a.go\r\n",
	} {
		f.Add(code)
	}

	f.Fuzz(func(t *testing.T, code string) {
		p, ok, err := Parse("a.go", code)

		switch {
		case err != nil && (ok || !reflect.DeepEqual(p, Port{})):
			t.Fatalf("Parse(%q) = %+v, %v with %v", code, p, ok, err)
		case !ok:
			return
		case p.Reviewed == "" || strings.ContainsAny(p.Reviewed, " \t\r\n") || len(p.Sources) == 0:
			t.Fatalf("Parse(%q) = %+v", code, p)
		}

		lines := []string{Marker + "@" + p.Reviewed}
		for _, s := range p.Sources {
			if s == "" || strings.ContainsAny(s, " \t\r\n") {
				t.Fatalf("Parse(%q) lists the Talos file %q", code, s)
			}

			lines = append(lines, "// "+s)
		}

		again, ok, err := Parse("a.go", file(lines...))
		if err != nil || !ok || !reflect.DeepEqual(again, p) {
			t.Errorf("Parse(%q) = %+v, written back reads %+v, %v, %v", code, p, again, ok, err)
		}
	})
}
