// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"strings"
	"testing"
)

const (
	signOff = "Signed-off-by: A <a@example.com>"
	// last is the newest release before the changes of a test.
	last = "v0.3.1"
)

// TestParse checks each part of a header, a breaking change marked either way,
// the summary from the body's first paragraph alone, and a header that is not
// a Conventional Commits header.
func TestParse(t *testing.T) {
	for _, c := range []struct {
		msg  string
		want Change
		ok   bool
	}{
		{
			"feat(update): move every requirement (#32)\n\nOne\nparagraph.\n\nAnother.\n\n" + signOff,
			Change{
				Type: feat, Scope: "update", Description: "move every requirement (#32)",
				Summary: "One paragraph.",
			},
			true,
		},
		{"fix: a bug\n\n" + signOff, Change{Type: fix, Description: "a bug"}, true},
		{"refactor(x)!: drop a flag", Change{
			Type: "refactor", Scope: "x",
			Description: "drop a flag", Breaking: true,
		}, true},
		{"feat: a flag\n\nWhy.\n\nBREAKING CHANGE: the old one is gone", Change{
			Type:        feat,
			Description: "a flag", Summary: "Why.", Breaking: true,
		}, true},
		{"Merge pull request #1 from a/b", Change{}, false},
		{"Fix: capitalized", Change{}, false},
	} {
		got, ok := Parse(Commit{Message: c.msg})
		if got != c.want || ok != c.ok {
			t.Errorf("Parse(%q) = %+v, %v, want %+v, %v", c.msg, got, ok, c.want, c.ok)
		}
	}
}

// TestNext checks the first release, each kind of bump, the largest of several
// winning, a breaking change before 1.0.0 and after, nothing due, and a last
// version that is no release.
func TestNext(t *testing.T) {
	feature, bug := Change{Type: feat}, Change{Type: fix}
	perf, docs := Change{Type: "perf"}, Change{Type: "docs"}
	breaking := Change{Type: fix, Breaking: true}
	for _, c := range []struct {
		last    string
		changes []Change
		want    string
		due     bool
	}{
		{"", []Change{docs, bug}, First, true},
		{"", []Change{docs}, "", false},
		{last, []Change{bug}, "v0.3.2", true},
		{last, []Change{perf}, "v0.3.2", true},
		{last, []Change{bug, feature}, "v0.4.0", true},
		{last, []Change{breaking}, "v0.4.0", true},
		{"v1.3.1", []Change{feature, breaking}, "v2.0.0", true},
		{"v1.3.1", []Change{docs}, "", false},
	} {
		got, due, err := Next(c.last, c.changes)
		if err != nil || got != c.want || due != c.due {
			t.Errorf("Next(%q, %v) = %q, %v, %v, want %q, %v",
				c.last, c.changes, got, due, err, c.want, c.due)
		}
	}
	for _, bad := range []string{"v1.0.0-rc.1", "1.0.0", "latest"} {
		if _, _, err := Next(bad, []Change{bug}); err == nil {
			t.Errorf("Next(%q) succeeded", bad)
		}
	}
}

// TestPlan checks the notes: the counts, sections in order, a breaking change
// under its own section whatever its type and with its summary, the other
// changes by area, the larger first and a small one open, each named by its
// project or else its scope, a mention put in a code span, the contributors by
// name, and changes that move nothing and headers that are not Conventional
// Commits left out.
func TestPlan(t *testing.T) {
	const conform = "toolchains/siderolabs/conform/cmd/validate/main.go"
	commits := []Commit{
		{Message: "docs: say how to contribute\n\nWhy.\n\n" + signOff, Author: "A"},
		{
			SHA: "c3", Author: "A", Paths: []string{conform},
			Message: "fix(conform): check a header without its number (#34)\n\n" +
				"A squash\nmerge appends it.\n\n" + signOff,
		},
		{
			SHA: "c2", Author: "B", Paths: []string{".github/workflows/release.yaml"},
			Message: "feat(ci): cut releases (#35)\n\nCo-authored-by: A <a@example.com>",
		},
		{SHA: "c1", Author: "B", Message: "feat: stamp @id in each VEX"},
		{SHA: "c0", Author: "B", Paths: []string{".github/x.yaml"}, Message: "feat: a workflow"},
		{
			SHA: "b1", Author: "C", Paths: []string{conform},
			Message: "refactor(x)!: drop a flag\n\nUse the other.",
		},
		{Message: "Merge branch 'a'", Author: "D"},
	}
	version, notes, due, err := Plan("v0.1.0", commits, Layout{})
	if err != nil || !due || version != "v0.2.0" {
		t.Fatalf("Plan = %q, %v, %v, want v0.2.0, true", version, due, err)
	}
	want := `1 breaking change, 3 features and 1 fix.

## Breaking changes

- **siderolabs/conform:** drop a flag b1

  Use the other.

## Features

<details open><summary>CI and releases (2)</summary>

- **ci:** cut releases (#35) c2
- a workflow c0

</details>

<details open><summary>Workspace (1)</summary>

- stamp ` + "`@id`" + ` in each VEX c1

</details>

## Fixes

<details open><summary>Checks (1)</summary>

- **siderolabs/conform:** check a header without its number (#34) c3

</details>

## Contributors

- A
- B
- C
- D
`
	if notes != want {
		t.Errorf("notes =\n%s\nwant\n%s", notes, want)
	}
	if _, _, due, err := Plan("v0.1.0", commits[:1], Layout{}); due || err != nil {
		t.Errorf("Plan of docs alone = %v, %v, want no release", due, err)
	}
}

// TestCollapsed checks that an area with more changes than openUpTo is
// collapsed.
func TestCollapsed(t *testing.T) {
	changes := make([]Change, openUpTo+1)
	for i := range changes {
		changes[i] = Change{Type: fix, Description: "a bug", Area: Libraries}
	}
	const collapsed = "<details><summary>Libraries (4)</summary>"
	if notes := Notes(changes, nil); !strings.Contains(notes, collapsed) {
		t.Errorf("notes =\n%s\nwant Libraries collapsed", notes)
	}
}

// TestEscape checks that a mention is put in a code span, and that one already
// in a code span, an email address and a path are left alone.
func TestEscape(t *testing.T) {
	for in, want := range map[string]string{
		"@id stamps":                 "`@id` stamps",
		"by @a-b, and (@c)":          "by `@a-b`, and (`@c`)",
		"`@id` and a@example.com":    "`@id` and a@example.com",
		"npm i @scope/pkg, x/@y":     "npm i `@scope`/pkg, x/@y",
		"no mention @ all, nor @-x.": "no mention @ all, nor @-x.",
	} {
		if got := escape(in); got != want {
			t.Errorf("escape(%q) = %q, want %q", in, got, want)
		}
	}
}
