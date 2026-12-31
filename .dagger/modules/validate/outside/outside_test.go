// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outside_test

import (
	"strings"
	"testing"

	"dagger/validate/outside"
)

const (
	dir  = "modules/o/r/cmd/tool"
	lock = dir + "/lock.json"
	// other is a file of another module of the same repository.
	other = "modules/o/base/cmd/base/lock.json"

	// ended begins the error of a check with nothing to judge.
	ended = "could not run: "

	// The names of the planted checks and generator.
	misjudged              = "control-misjudged"
	controls, lint, writes = "planted", "lint", "lock"
)

// holds is a repository that has the module, its lock and another's.
func holds(p string) bool { return p == dir || p == lock || p == other }

func TestJudge(t *testing.T) {
	passed := outside.Ended{Name: controls, Planted: true}

	for _, tt := range []struct {
		name   string
		module outside.Module
		rule   string
		says   string
	}{
		{"a module that works", outside.Module{Checks: []outside.Ended{
			passed, {Name: lint, Says: ended + "it examined nothing"},
		}, Generators: []outside.Ended{{Name: "format"}}}, "", ""},
		{"no checks", outside.Module{}, "", ""},
		{"does not load", outside.Module{Unloaded: "no such module"}, outside.RuleUnloaded, "no such"},
		{"controls that fail", outside.Module{Checks: []outside.Ended{
			{Name: controls, Planted: true, Says: misjudged},
		}}, outside.RuleControls, misjudged},
		{"no controls", outside.Module{
			Checks: []outside.Ended{{Name: lint}},
		}, outside.RuleUncontrolled, "none that plants"},
		{"a check that asks for a file of another module", outside.Module{Checks: []outside.Ended{
			passed, {Name: lint, Says: ended + "stat " + other + ": no such file"},
		}}, outside.RuleNamesPath, other},
		{"a generator that asks for one, at the end of a sentence", outside.Module{
			Generators: []outside.Ended{{Name: writes, Says: "It has no " + other + "."}},
		}, outside.RuleNamesPath, other},
		{"a check that asks for one where a tool sees the repository", outside.Module{
			Checks: []outside.Ended{passed, {Name: lint, Says: ended + "open /mnt/" + other}},
		}, outside.RuleNamesPath, other},
		{"a generator that asks for one from its directory", outside.Module{
			Generators: []outside.Ended{{Name: writes, Says: "open ./" + other}},
		}, outside.RuleNamesPath, other},
		{"a message with a directory's address", outside.Module{Generators: []outside.Ended{
			{Name: writes, Says: "https://github.com/o/r/" + dir + " has no pins"},
		}}, "", ""},
		{"a message with the module's address", outside.Module{Generators: []outside.Ended{
			{Name: writes, Says: "github.com/o/r/" + lock + "@v1 has no pins"},
		}}, "", ""},
		{"a message with a path of the workspace", outside.Module{Generators: []outside.Ended{
			{Name: writes, Says: "modules/mine/lock.json is not JSON"},
		}}, "", ""},
		{"a generator that writes its own lock", outside.Module{Generators: []outside.Ended{
			{Name: writes, Writes: []string{"README.md", lock}},
		}}, outside.RuleWrites, lock},
		{"a generator that writes another module's lock", outside.Module{Generators: []outside.Ended{
			{Name: writes, Writes: []string{"./" + other}},
		}}, outside.RuleWrites, other},
		{"a generator that writes a file of the workspace", outside.Module{Generators: []outside.Ended{
			{Name: "advisories", Writes: []string{"advisories.json"}},
		}}, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.module.Name, tt.module.Dir = "tool", dir

			found := outside.Judge([]outside.Module{tt.module}, holds)
			if tt.rule == "" {
				if len(found) != 0 {
					t.Fatalf("it found %v", found)
				}

				return
			}

			if len(found) != 1 || found[0].Rule != tt.rule || found[0].URI != dir ||
				!strings.Contains(found[0].Message, tt.says) {
				t.Errorf("it found %v, want one of %s that says %q", found, tt.rule, tt.says)
			}
		})
	}
}

func TestTable(t *testing.T) {
	got := outside.Table([]outside.Module{
		{Name: "a", Checks: []outside.Ended{{Name: controls, Planted: true}, {Name: lint}}},
		{Name: "b", Generators: []outside.Ended{
			{Name: writes, Writes: []string{"x", "y"}},
			{Name: "format", Says: "no\n a|b " + strings.Repeat("é", 300)},
		}},
	})
	for _, want := range []string{
		"| a | 2 | 1 | 0 |", "| b | 0 | 0 | 2 |", "| a | lint | passed |", "| b | lock | writes x, y |",
		`| b | format | failed: no a\|b ` + strings.Repeat("é", 232) + "… |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the table has no %q:\n%s", want, got)
		}
	}
}
