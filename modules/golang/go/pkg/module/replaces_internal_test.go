// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// goModRequiring returns a go.mod of module path that requires each of requires.
func goModRequiring(path string, requires ...string) string {
	var b strings.Builder
	b.WriteString("module " + path + "\n\ngo 1.27\n")

	if len(requires) > 0 {
		b.WriteString("\nrequire (\n")

		for _, r := range requires {
			b.WriteString("\t" + r + " v0.0.0-00010101000000-000000000000\n")
		}

		b.WriteString(")\n")
	}

	return b.String()
}

const ws = "github.com/khrisrichardson/khres/"

// A module's workspace replaces are the repository's modules it requires and
// those they require in turn, each by its directory relative to the module's,
// and none of what it requires from elsewhere.
func TestReplacesFor(t *testing.T) {
	mods := map[string]string{
		"modules/a/a/cmd/a":   goModRequiring("dagger/a", ws+"modules/a/a/pkg", "dagger.io/dagger"),
		"modules/a/a/pkg":     goModRequiring(ws+"modules/a/a/pkg", ws+"modules/b/b/pkg"),
		"modules/b/b/pkg":     goModRequiring(ws+"modules/b/b/pkg", ws+"modules/a/a/pkg"),
		"modules/c/c/pkg":     goModRequiring(ws + "modules/c/c/pkg"),
		".dagger/modules/a":   goModRequiring("dagger/a", ws+"modules/c/c/pkg"),
		"modules/a/a/cmd/new": goModRequiring("dagger/new"),
	}

	cases := map[string]map[string]string{
		"modules/a/a/cmd/a": {
			ws + "modules/a/a/pkg": "../../pkg",
			ws + "modules/b/b/pkg": "../../../../b/b/pkg",
		},
		"modules/a/a/pkg":     {ws + "modules/b/b/pkg": "../../../b/b/pkg"},
		".dagger/modules/a":   {ws + "modules/c/c/pkg": "../../../modules/c/c/pkg"},
		"modules/c/c/pkg":     {},
		"modules/a/a/cmd/new": {},
	}
	for dir, want := range cases {
		got, err := ReplacesFor(dir, mods)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}

		if !maps.Equal(got, want) {
			t.Errorf("%s: ReplacesFor = %v, want %v", dir, got, want)
		}
	}

	if _, err := ReplacesFor("nowhere", mods); err == nil {
		t.Error("ReplacesFor found replaces for a directory with no go.mod")
	}

	mods["modules/d/d/pkg"] = goModRequiring(ws + "modules/c/c/pkg")
	if _, err := ReplacesFor(".dagger/modules/a", mods); err == nil {
		t.Error("ReplacesFor chose between two modules of one path")
	}
}

// A module that imports another its go.mod does not require yet gets that
// module's replace, and those of what it requires or imports in turn.
func TestReplacesWithUnrequired(t *testing.T) {
	const (
		main  = ".dagger/modules/main"
		one   = "modules/one"
		two   = "modules/two"
		three = "modules/three"
	)

	mods := map[string]string{
		main:  goModRequiring("dagger/main"),
		one:   goModRequiring(ws+one, ws+two),
		two:   goModRequiring(ws + two),
		three: goModRequiring(ws + three),
	}
	unrequired := map[string][]string{main: {ws + one}, two: {ws + three}}

	got, err := ReplacesWith(main, mods, unrequired)
	if err != nil {
		t.Fatal(err)
	}

	const up = "../../../"

	want := map[string]string{ws + one: up + one, ws + two: up + two, ws + three: up + three}
	if !maps.Equal(got, want) {
		t.Errorf("ReplacesWith = %v, want %v", got, want)
	}
}

// WithReplaces writes the workspace replaces as one block where the first of
// them stood, leaves every other replace, and removes the block when there are
// none; what it writes is the part Replaces masks, and nothing else.
func TestWithReplaces(t *testing.T) {
	b, err := os.ReadFile("testdata/port.go.mod")
	if err != nil {
		t.Fatal(err)
	}

	before := string(b)
	replaces := map[string]string{
		ws + "modules/dagger/dagger/pkg": "../../../../dagger/dagger/pkg",
		ws + "modules/yaml/go-yaml/pkg":  "../../../../yaml/go-yaml/pkg",
	}

	got := WithReplaces(before, replaces)
	if strings.Contains(got, "modules/git/git") {
		t.Error("WithReplaces kept a replace it was not given")
	}

	if !strings.Contains(got, "github.com/google/uuid => github.com/google/uuid v1.6.0") {
		t.Error("WithReplaces removed a held version")
	}

	if again := WithReplaces(got, replaces); again != got {
		t.Errorf("WithReplaces is not idempotent:\n%s", again)
	}

	if WithReplaces(WithReplaces(before, nil), replaces) != got {
		t.Error("WithReplaces wrote a different block after removing it")
	}

	if strings.Contains(WithReplaces(before, nil), workspaceReplacesComment) {
		t.Error("WithReplaces kept the reason for no replaces")
	}

	pkg := ws + "modules/a/a/pkg"
	single := goModRequiring("dagger/a") + "\n" + workspaceReplacesComment +
		"replace " + pkg + " => ../pkg\n"

	one := WithReplaces(single, map[string]string{pkg: "../../pkg"})
	if !strings.HasSuffix(one, workspaceReplacesComment+"replace "+pkg+" => ../../pkg\n") ||
		strings.Count(one, "replace") != 1 {
		t.Errorf("WithReplaces of one replace, which go mod tidy writes on one line:\n%s", one)
	}

	for _, after := range []string{got, WithReplaces(before, nil), before} {
		m0, _ := maskWorkspaceReplaces(before)

		m1, _ := maskWorkspaceReplaces(after)
		if m0.Text != m1.Text {
			t.Errorf("WithReplaces changed what Replaces does not own:\n%s", m1.Text)
		}
	}
}

// A module's replace of itself by its own directory, which Go ignores, is a
// workspace replace, so WithReplaces leaves it out.
func TestWithReplacesSelf(t *testing.T) {
	before := goModRequiring(ws+"modules/a/a") + "\n" + workspaceReplacesComment + "replace (\n" +
		"\t" + ws + "modules/a/a => .\n" +
		"\t" + ws + "modules/b/b/pkg => ../../b/b/pkg\n)\n"

	got := WithReplaces(before, map[string]string{ws + "modules/b/b/pkg": "../../b/b/pkg"})
	if strings.Contains(got, "=> .\n") || strings.Count(got, "replace ") != 1 {
		t.Errorf("WithReplaces kept the self-replace:\n%s", got)
	}
}

// A replace by a directory without the generator's comment belongs to its writer: it
// stays, with its reason, and the module it replaces gets no second one.
func TestWithReplacesKeepsAnothers(t *testing.T) {
	const (
		reason = "\n// Our fork: v1.2.0 loses writes.\n"
		lib    = "github.com/up/lib"
		own    = "example.com/own"
	)

	generated := workspaceReplacesComment + "replace " + own + " => ./own\n"

	for name, tc := range map[string]struct {
		replaces, want string
	}{
		"a fork":              {reason + "replace " + lib + " => ./forks/lib\n", "\n" + generated},
		"no reason":           {"\nreplace " + lib + " => ./forks/lib\n", "\n" + generated},
		"the same module":     {reason + "replace " + own + " => ./own/\n", ""},
		"quoted":              {reason + "replace \"" + own + "\" => ./elsewhere\n", ""},
		"at one version":      {reason + "replace " + own + " v1.0.0 => ./old\n", "\n" + generated},
		"a comment naming it": {"\n// replace " + own + " => ./own\n", "\n" + generated},
		"a mixed block": {
			"\nreplace (\n\t" + own + " => ./own/ // ours\n\t" + lib + " => " + lib + " v1.1.0\n)\n", "",
		},
		"a block with its reason beside it": {
			"\nreplace ( // Ours.\n\t" + own + " => ./elsewhere\n\t" + lib + " => ./forks/lib\n)\n", "",
		},
		"a replace commented out": {
			"\nreplace (\n\t//" + own + " => ./own\n\t" + lib + " => ./forks/lib\n)\n",
			"\n" + generated,
		},
		"a block with no space before it": {
			"\nreplace(\n\t" + own + " => ./elsewhere\n\t" + lib + " => ./forks/lib\n)\n", "",
		},
		"a tab after the keyword":  {reason + "replace\t" + own + " => ./elsewhere\n", ""},
		"a word that starts alike": {"\n// x\nreplaced " + own + " => ./own\n", "\n" + generated},
		"another block": {
			"\nreplace (\n\t" + lib + " => ./forks/lib\n)\n\ntool (\n\t" + own + "\n)\n",
			"\n" + generated,
		},
	} {
		before := goModRequiring("example.com/app", own, lib)

		given := map[string]string{own: "./own"}

		got := WithReplaces(before+tc.replaces, given)
		if want := before + tc.want + tc.replaces; got != want {
			t.Errorf("%s: WithReplaces = %s\nwant %s", name, got, want)
		}

		if again := WithReplaces(got, given); again != got || len(given) != 1 {
			t.Errorf("%s: WithReplaces again = %s\nwant %s", name, again, got)
		}

		if m, err := maskWorkspaceReplaces(got); err != nil || m.Text != before+tc.replaces {
			t.Errorf("%s: the mask leaves %s, %v\nwant all that is another's", name, m.Text, err)
		}
	}
}

func TestLocalReplaces(t *testing.T) {
	got, err := LocalReplaces("tools/a/go.mod",
		"module a\n\ngo 1.26\n\nreplace (\n\tlib => ../../lib\n\tx => example.com/x v1.0.0\n)\n")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got, []string{"lib"}) {
		t.Errorf("LocalReplaces = %v, want [lib]", got)
	}
}
