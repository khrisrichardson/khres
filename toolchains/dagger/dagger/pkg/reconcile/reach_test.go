// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"slices"
	"testing"
)

// through counts each module once for a directory, however many of its
// paths reach it, and breaks a tie by the directory's name.
func TestThrough(t *testing.T) {
	byModule := map[string][]string{
		"a": {"pkg/workspace/files.go", "pkg/workspace/pins.go", "a/main.go"},
		"b": {"pkg/workspace/files.go"},
		"c": {"pkg/discover/discover.go", "c/main.go"},
		"d": {},
	}
	if dir, n := through(byModule); dir != "pkg/workspace" || n != 2 {
		t.Errorf("through = %q, %d, want pkg/workspace, 2", dir, n)
	}
	tie := map[string][]string{"a": {"z/x.go"}, "b": {"y/x.go"}}
	if dir, n := through(tie); dir != "y" || n != 1 {
		t.Errorf("through = %q, %d, want y, 1", dir, n)
	}
	if dir, n := through(map[string][]string{"a": nil}); dir != "" || n != 0 {
		t.Errorf("through = %q, %d, want none", dir, n)
	}
}

// The summary's line counts what is reached and names the directory that
// reaches the most modules; the generators and modules follow, folded away,
// and a list with nothing in it is left out.
func TestReachedString(t *testing.T) {
	r := Reached{
		Generators: []string{"dagger-generate/toolchains", "go-sdk/generate"},
		Modules:    []string{"a", "b"},
		Of:         59,
		Through:    "toolchains/dagger/dagger/pkg/workspace",
		Most:       2,
	}
	want := "**Reconcile:** wakes 2 generators and generates the SDK code of 2 of 59 " +
		"modules, most through `toolchains/dagger/dagger/pkg/workspace` (2).\n" +
		"\n<details><summary>Generators woken</summary>\n\n" +
		"- `dagger-generate/toolchains`\n- `go-sdk/generate`\n\n</details>\n" +
		"\n<details><summary>Modules whose SDK code is generated</summary>\n\n" +
		"- `a`\n- `b`\n\n</details>\n"
	if got := r.String(); got != want {
		t.Errorf("String =\n%s\nwant\n%s", got, want)
	}
	one := Reached{Generators: []string{"transform/docs"}, Of: 59}
	want = "**Reconcile:** wakes 1 generator and generates the SDK code of 0 of 59 modules.\n" +
		"\n<details><summary>Generators woken</summary>\n\n- `transform/docs`\n\n</details>\n"
	if got := one.String(); got != want {
		t.Errorf("String =\n%s\nwant\n%s", got, want)
	}
}

// The code the Go SDK's generator writes whole is what a change to SDK code
// is told apart by, so it holds the generated Go files.
func TestGeneratedCode(t *testing.T) {
	got := generatedCode()
	for _, p := range []string{"**/dagger.gen.go", "**/internal/dagger/**"} {
		if !slices.Contains(got, p) {
			t.Errorf("generatedCode() = %q, want it to hold %s", got, p)
		}
	}
}
