// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/declarations"
)

// through counts each module once for a directory, however many of its
// paths reach it, and breaks a tie by the directory's name.
func TestThrough(t *testing.T) {
	byModule := map[string][]string{
		"a": {"pkg/workspace/files.go", "pkg/workspace/pins.go", "a/a.go"},
		"b": {"pkg/workspace/files.go"},
		"c": {"pkg/discovery/discovery.go", "c/main.go"},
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
		Through:    "modules/dagger/dagger/pkg/workspace",
		Most:       2,
		Why:        map[string][]string{"go-sdk/generate": {"b/b.go"}},
	}

	want := "**Reconcile:** wakes 2 generators and generates the SDK code of 2 of 59 " +
		"modules, most through `modules/dagger/dagger/pkg/workspace` (2).\n" +
		"\n<details><summary>Generators woken</summary>\n\n" +
		"- `dagger-generate/toolchains`\n- `go-sdk/generate`, by `b/b.go`\n\n</details>\n" +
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

// A generator's line names the first paths that woke it, and counts the rest.
func TestBy(t *testing.T) {
	for _, tc := range []struct {
		paths []string
		want  string
	}{
		{nil, ""},
		{[]string{"a"}, ", by `a`"},
		{[]string{"a", "b", "c"}, ", by `a`, `b`, `c`"},
		{[]string{"a", "b", "c", "d", "e"}, ", by `a`, `b`, `c` and 2 more"},
	} {
		if got := by(tc.paths); got != tc.want {
			t.Errorf("by(%q) = %q, want %q", tc.paths, got, tc.want)
		}
	}
}

// A module that uses a changed module as a client has its bindings generated
// again; a changed module is counted once, among the changed.
func TestUsers(t *testing.T) {
	const lib, base = "lib", "base"

	clients := map[string][]string{
		"a":  {lib},
		"b":  {lib, "other"},
		"c":  {"other"},
		lib:  {base},
		base: nil,
	}
	got := users([]string{lib, base}, clients)

	want := []string{"a", "b"}
	if !slices.Equal(got, want) {
		t.Errorf("users = %q, want %q", got, want)
	}

	if got := users(nil, clients); len(got) != 0 {
		t.Errorf("users of nothing = %q, want none", got)
	}
}

func TestReachedStringBindings(t *testing.T) {
	r := Reached{Modules: []string{"lib"}, Bindings: []string{"a"}, Of: 3}

	want := "**Reconcile:** wakes 0 generators and generates the SDK code of 1 of 3 " +
		"modules, and the client bindings of 1 more module.\n" +
		"\n<details><summary>Modules whose SDK code is generated</summary>\n\n" +
		"- `lib`\n\n</details>\n" +
		"\n<details><summary>Modules whose client bindings are generated</summary>\n\n" +
		"- `a`\n\n</details>\n"
	if got := r.String(); got != want {
		t.Errorf("String =\n%s\nwant\n%s", got, want)
	}
}

// The code each SDK's generator writes whole is what a change to SDK code is
// told apart by, so it holds the files each writes whole, and nothing it
// shares.
func TestGeneratedCode(t *testing.T) {
	builtins := map[string]declarations.SDK{
		"go": {Generator: declaration.Files{Outputs: []declaration.Output{
			{Kind: declaration.Exclusive, Paths: []string{"**/dagger.gen.go", "**/internal/dagger/**"}},
			{Kind: declaration.Shared, Paths: []string{"**/go.mod"}, Part: declaration.Layout()},
		}}},
		"python": {Generator: declaration.Files{Outputs: []declaration.Output{
			{Kind: declaration.Exclusive, Paths: []string{"**/sdk/**"}},
		}}},
	}

	got := generatedCode(builtins)

	want := []string{"**/dagger.gen.go", "**/internal/dagger/**", "**/sdk/**"}
	if !slices.Equal(got, want) {
		t.Errorf("generatedCode = %q, want %q", got, want)
	}
}
