// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
)

// through counts each module once for a directory, however many of its
// paths affect it, and breaks a tie by the directory's name.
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

// The summary's line counts what is affected and names the directory that
// affects the most modules; the generators and modules follow, folded away,
// and a list with nothing in it is left out.
func TestAffectedString(t *testing.T) {
	r := Affected{
		Generators: []string{"dagger-generate/tools", "go-sdk/generate"},
		Modules:    []string{"a", "b"},
		Of:         59,
		Through:    "modules/khrisrichardson/khres/engine/workspace",
		Most:       2,
		Reasons:    map[string][]string{"go-sdk/generate": {"b/b.go"}},
	}

	want := "**Reconcile:** affects 2 generators and generates the SDK code of 2 of 59 " +
		"modules, most through `modules/khrisrichardson/khres/engine/workspace` (2).\n" +
		"\n<details><summary>Generators affected</summary>\n\n" +
		"- `dagger-generate/tools`\n- `go-sdk/generate`, by `b/b.go`\n\n</details>\n" +
		"\n<details><summary>Modules whose code the change affects</summary>\n\n" +
		"- `a`\n- `b`\n\n</details>\n"
	if got := r.String(); got != want {
		t.Errorf("String =\n%s\nwant\n%s", got, want)
	}

	one := Affected{Generators: []string{"transform/docs"}, Of: 59}

	want = "**Reconcile:** affects 1 generator and generates the SDK code of 0 of 59 modules.\n" +
		"\n<details><summary>Generators affected</summary>\n\n- `transform/docs`\n\n</details>\n"
	if got := one.String(); got != want {
		t.Errorf("String =\n%s\nwant\n%s", got, want)
	}
}

// A generator's line names the first paths that affected it, and counts the rest.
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

// What the SDK's generator writes besides the modules whose own code changed is
// listed apart.
func TestBesides(t *testing.T) {
	got := besides([]string{"b"}, []string{"a", "b", "z"})
	if want := []string{"a", "z"}; !slices.Equal(got, want) {
		t.Errorf("besides = %q, want %q", got, want)
	}
}

// Every module's code is said once, with why.
func TestAffectedStringEvery(t *testing.T) {
	r := Affected{Of: 3, Through: "pkg", Most: 1, Every: "x changed"}

	want := "**Reconcile:** affects 0 generators and generates the SDK code of every module, 3, " +
		"since x changed.\n"
	if got := r.String(); got != want {
		t.Errorf("String =\n%s\nwant\n%s", got, want)
	}
}

func TestAffectedStringBindings(t *testing.T) {
	r := Affected{Modules: []string{"lib"}, Bindings: []string{"a"}, Of: 3}

	want := "**Reconcile:** affects 0 generators and generates the SDK code of 1 of 3 " +
		"modules, and the client bindings of 1 more module.\n" +
		"\n<details><summary>Modules whose code the change affects</summary>\n\n" +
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
		"go": {Generator: model.Files{Outputs: []model.Output{
			{Kind: model.Exclusive, Paths: []string{"**/dagger.gen.go", "**/internal/dagger/**"}},
			{Kind: model.Shared, Paths: []string{"**/go.mod"}, Part: model.Layout()},
		}}},
		"python": {Generator: model.Files{Outputs: []model.Output{
			{Kind: model.Exclusive, Paths: []string{"**/sdk/**"}},
		}}},
	}

	got := generatedCode(builtins)

	want := []string{"**/dagger.gen.go", "**/internal/dagger/**", "**/sdk/**"}
	if !slices.Equal(got, want) {
		t.Errorf("generatedCode = %q, want %q", got, want)
	}
}
