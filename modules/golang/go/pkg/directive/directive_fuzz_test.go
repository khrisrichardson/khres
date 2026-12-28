// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package directive_test

import (
	"testing"

	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/directive"
)

// FuzzCheck checks that a module whose go directive names what its violation wants
// has none: Check never asks for a release that it then refuses.
func FuzzCheck(f *testing.F) {
	const (
		library = "module example.com/lib\n\ngo 1.26.0\n"
		command = "module example.com/cmd\n\ngo 1.27.5\n\nrequire example.com/lib v0.0.0\n\n" +
			"replace example.com/lib => ../a\n"
	)

	f.Add(library, command, "go1.27.5", "example.com/a 1.27.0\n")
	f.Add("module example.com/lib\n", command, "1.27.5", "example.com/a\n\nexample.com/b 1.25\n")
	f.Add(library, "module example.com/cmd\n\ngo 1.27\n", "go1.27.5 X:nodwarf5", "")
	f.Add(library, command, "go1.28rc1", "example.com/a 1.28rc1\n")
	f.Add(library, command, "devel go1.28-0123456", "")

	f.Fuzz(func(t *testing.T, library, command, toolchain, list string) {
		mods := map[string][]byte{"a": []byte(library), "b": []byte(command)}
		graphs := map[string][]directive.Requirement{
			"a": directive.Graph(list), "b": directive.Graph(list),
		}

		violations, err := directive.Check(mods, toolchain, graphs)
		if err != nil {
			return
		}

		for _, v := range violations {
			mods[v.Dir] = naming(t, mods[v.Dir], v)
		}

		again, err := directive.Check(mods, toolchain, graphs)
		if err != nil {
			t.Fatalf("after its fixes: %v", err)
		}

		if len(again) > 0 {
			t.Errorf("after its fixes, for the toolchain %q: %v", toolchain, again)
		}
	})
}

// naming returns contents, a go.mod, whose go directive names what v wants.
func naming(t *testing.T, contents []byte, v directive.Violation) []byte {
	t.Helper()

	file, err := modfile.Parse("go.mod", contents, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err = file.AddGoStmt(v.Want); err != nil {
		t.Fatalf("%s: no go.mod can name %q: %v", v.Dir, v.Want, err)
	}

	fixed, err := file.Format()
	if err != nil {
		t.Fatal(err)
	}

	return fixed
}
