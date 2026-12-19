// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// typeName is what a header's type may be.
var typeName = regexp.MustCompile(`^[a-z]+$`)

// FuzzParse checks that a change Parse reads holds a header's parts on one
// line each, that the header written back from them reads as the same change,
// and that a message Check admits is one Parse reads, of one of the Types, and
// one Next counts without an error.
func FuzzParse(f *testing.F) {
	for _, message := range []string{
		"feat(update): move every requirement (#32)\n\nOne\nparagraph.\n\nAnother.\n\n" + signOff,
		"fix: a bug\n\n" + signOff,
		"refactor(x)!: drop a flag",
		"feat: a flag\n\nWhy.\n\nBREAKING CHANGE: the old one is gone",
		"Merge pull request #1 from a/b",
		"Fix: capitalized",
		"feat(dagger): add a check\n\nBody.\n",
		"fix!: drop an argument (#31)\n\nBody.\n",
		"feat(a)(b): add a check",
		"  docs: say why  \n\n\n",
	} {
		f.Add(message)
	}

	f.Fuzz(func(t *testing.T, message string) {
		c, ok := Parse(Commit{Message: message})
		if ok {
			parts(t, message, &c)
		} else if c != (Change{}) {
			t.Errorf("Parse(%q) = %+v with false, want no change", message, c)
		}

		if Check(message) != nil {
			return
		}

		if !ok || !slices.Contains(Types, c.Type) {
			t.Fatalf("Check(%q) admits what Parse reads as %+v, %v", message, c, ok)
		}

		if _, _, err := Next(last, []Change{c}); err != nil {
			t.Errorf("Next(%q, %+v) = %v", last, c, err)
		}
	})
}

// parts checks the change Parse read from message.
func parts(t *testing.T, message string, c *Change) {
	t.Helper()

	if !typeName.MatchString(c.Type) || strings.ContainsAny(c.Scope, "()\n") ||
		c.Description == "" || strings.Contains(c.Description, "\n") ||
		strings.Contains(c.Summary, "\n") || c.Summary != strings.TrimSpace(c.Summary) {
		t.Fatalf("Parse(%q) = %+v", message, c)
	}

	head := c.Type
	if c.Scope != "" {
		head += "(" + c.Scope + ")"
	}

	_, body, _ := strings.Cut(strings.TrimSpace(message), "\n")
	if c.Breaking && !breakingFooter.MatchString(body) {
		head += "!"
	}

	again, ok := Parse(Commit{Message: head + ": " + c.Description + "\n" + body})
	if !ok || again != *c {
		t.Errorf("Parse(%q) = %+v, but the header written back reads %+v, %v", message, c, again, ok)
	}
}
