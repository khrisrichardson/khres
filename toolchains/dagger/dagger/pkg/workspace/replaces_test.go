// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"maps"
	"os"
	"strings"
	"testing"
)

// goMod returns a go.mod of module path that requires each of requires.
func goMod(path string, requires ...string) string {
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

// A module's workspace replaces are the workspace modules it requires and
// those they require in turn, each by its directory relative to the module's,
// and none of what it requires from elsewhere.
func TestReplacesFor(t *testing.T) {
	mods := map[string]string{
		"toolchains/a/a/cmd/a":   goMod("dagger/a", ws+"toolchains/a/a/pkg", "dagger.io/dagger"),
		"toolchains/a/a/pkg":     goMod(ws+"toolchains/a/a/pkg", ws+"toolchains/b/b/pkg"),
		"toolchains/b/b/pkg":     goMod(ws+"toolchains/b/b/pkg", ws+"toolchains/a/a/pkg"),
		"toolchains/c/c/pkg":     goMod(ws + "toolchains/c/c/pkg"),
		".dagger/modules/a":      goMod("dagger/a", ws+"toolchains/c/c/pkg"),
		"toolchains/a/a/cmd/new": goMod("dagger/new"),
	}
	cases := map[string]map[string]string{
		"toolchains/a/a/cmd/a": {
			ws + "toolchains/a/a/pkg": "../../pkg",
			ws + "toolchains/b/b/pkg": "../../../../b/b/pkg",
		},
		"toolchains/a/a/pkg":     {ws + "toolchains/b/b/pkg": "../../../b/b/pkg"},
		".dagger/modules/a":      {ws + "toolchains/c/c/pkg": "../../../toolchains/c/c/pkg"},
		"toolchains/c/c/pkg":     {},
		"toolchains/a/a/cmd/new": {},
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
	mods["toolchains/d/d/pkg"] = goMod(ws + "toolchains/c/c/pkg")
	if _, err := ReplacesFor(".dagger/modules/a", mods); err == nil {
		t.Error("ReplacesFor chose between two modules of one path")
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
		ws + "toolchains/dagger/dagger/pkg": "../../../../dagger/dagger/pkg",
		ws + "toolchains/yaml/go-yaml/pkg":  "../../../../yaml/go-yaml/pkg",
	}
	got := WithReplaces(before, replaces)
	if strings.Contains(got, "toolchains/git/git") {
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
	pkg := ws + "toolchains/a/a/pkg"
	single := goMod("dagger/a") + "\nreplace " + pkg + " => ../../pkg\n"
	one := WithReplaces(single, map[string]string{pkg: "../../pkg"})
	if !strings.HasSuffix(one, workspaceReplacesComment+"replace "+pkg+" => ../../pkg\n") ||
		strings.Count(one, "replace") != 1 {
		t.Errorf("WithReplaces of one replace, which go mod tidy writes on one line:\n%s", one)
	}

	for _, after := range []string{got, WithReplaces(before, nil), before} {
		m0, _ := maskWorkspaceReplaces(before)
		m1, _ := maskWorkspaceReplaces(after)
		if m0.text != m1.text {
			t.Errorf("WithReplaces changed what Replaces does not own:\n%s", m1.text)
		}
	}
}

// The owner of the workspace replaces may change them, but not a held version,
// and the owners of the requirements and held versions may not change them.
func TestReplacesPart(t *testing.T) {
	b, err := os.ReadFile("testdata/port.go.mod")
	if err != nil {
		t.Fatal(err)
	}
	before := string(b)
	replaces := []Output{{Kind: Shared, Paths: []string{GoMods}, Part: Replaces()}}
	port := []Output{
		{Kind: Shared, Paths: []string{GoMods}, Part: GoReplaces()},
		{Kind: Shared, Paths: []string{GoMods}, Part: Tidy()},
	}
	others := func(name string, o []Output) map[string][]Output { return map[string][]Output{name: o} }
	dropped := strings.Replace(before,
		"\t"+ws+"toolchains/git/git => ../../../../git/git\n", "", 1)
	held := strings.Replace(before,
		"github.com/google/uuid v1.6.0", "github.com/google/uuid v1.6.1", 1)
	checkChanges(t, "go.mod", before, []change{
		{"replaces drops a workspace replace", dropped, replaces, others("port", port), true},
		{"replaces moves a held version", held, replaces, others("port", port), false},
		{"port drops a workspace replace", dropped, port, others("replaces", replaces), false},
	})
}

// A module's replace of itself by its own directory, which Go ignores, is a
// workspace replace, so WithReplaces leaves it out.
func TestWithReplacesSelf(t *testing.T) {
	before := goMod(ws+"toolchains/a/a") + "\n" + workspaceReplacesComment + "replace (\n" +
		"\t" + ws + "toolchains/a/a => .\n" +
		"\t" + ws + "toolchains/b/b/pkg => ../../b/b/pkg\n)\n"
	got := WithReplaces(before, map[string]string{ws + "toolchains/b/b/pkg": "../../b/b/pkg"})
	if strings.Contains(got, "=> .\n") || strings.Count(got, "replace ") != 1 {
		t.Errorf("WithReplaces kept the self-replace:\n%s", got)
	}
}
