// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outside_test

import (
	"path/filepath"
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
	format                 = "format"

	// stale is an outdated file.
	stale = "main.go"
)

// holds is a repository that has the module, its lock and another's.
func holds(p string) bool { return p == dir || p == lock || p == other }

// repairs is a module whose generator ended as e says on outdated files.
func repairs(e outside.Ended) outside.Module {
	return outside.Module{Repairs: []outside.Ended{e}}
}

// passes is a module whose check ended as says where all is in order.
func passes(module, name, says string) outside.Module {
	return outside.Module{Name: module, Passes: []outside.Ended{{Name: name, Says: says}}}
}

// waiting is a module whose generator needs more than the outdated files, and ended as e
// says on them.
func waiting(e outside.Ended) outside.Module {
	e.Name = "server-versions"
	m := repairs(e)
	m.Name = "pins"

	return m
}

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
		}, Generators: []outside.Ended{{Name: format}}}, "", ""},
		{"no checks", outside.Module{}, "", ""},
		{"does not load", outside.Module{Unloaded: "no such module"}, outside.RuleUnloaded, "no such"},
		{"controls that fail", outside.Module{Checks: []outside.Ended{
			{Name: controls, Planted: true, Says: misjudged},
		}}, outside.RuleControls, misjudged},
		{"a check that passes where all is in order", passes("a", lint, ""), "", ""},
		{
			"a check that fails where all is in order", passes("a", lint, ended+"no file"),
			outside.RuleRefuses, ended + "no file",
		},
		{"a check that has nothing to judge there", passes("pins", "held-fixes", ended), "", ""},
		{
			"a check that is said to have nothing to judge there and passes",
			passes("pins", "held-fixes", ""), outside.RuleRefuses, "without an advisories.json",
		},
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
		{"a message with an address that has a port", outside.Module{Generators: []outside.Ended{
			{Name: writes, Says: "https://git.example.com:8443/" + dir + " has no pins"},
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
		{"a generator that repairs outdated files", repairs(outside.Ended{
			Name: format, Writes: []string{stale},
		}), "", ""},
		{"a generator that leaves what it wrote", repairs(outside.Ended{
			Name: format, Writes: []string{stale}, Again: &outside.Ended{},
		}), "", ""},
		{"a generator that changes what it wrote", repairs(outside.Ended{
			Name: format, Writes: []string{stale}, Again: &outside.Ended{Writes: []string{stale}},
		}), outside.RuleUnsettled, "changes " + stale + " again"},
		{"a generator that fails on what it wrote", repairs(outside.Ended{
			Name: format, Writes: []string{stale}, Again: &outside.Ended{Says: misjudged},
		}), outside.RuleUnsettled, misjudged},
		{"a generator that fails on them", repairs(outside.Ended{
			Name: format, Says: misjudged,
		}), outside.RuleFails, misjudged},
		{
			"a generator that changes none", repairs(outside.Ended{Name: format}),
			outside.RuleIdle, "none of the outdated files",
		},
		{"a generator that changes none and keeps its own module", repairs(outside.Ended{
			Name: format, Keeps: true,
		}), "", ""},
		{"one that keeps its own module and fails", repairs(outside.Ended{
			Name: format, Keeps: true, Says: misjudged,
		}), outside.RuleFails, misjudged},
		{"a generator that writes its lock on them", repairs(outside.Ended{
			Name: writes, Writes: []string{stale, lock},
		}), outside.RuleWrites, lock},
		{"one that needs more and says so", waiting(outside.Ended{Says: misjudged}), "", ""},
		{"one that needs more and asks for a file of another module", waiting(outside.Ended{
			Says: "open /mnt/" + other + ": no such file",
		}), outside.RuleNamesPath, other},
		{"one that needs more and changes none", waiting(outside.Ended{}), "", ""},
		{
			"one that no longer needs more", waiting(outside.Ended{Writes: []string{stale}}),
			outside.RuleIdle, "though it is said to need",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.module.Name == "" {
				tt.module.Name = "tool"
			}

			tt.module.Dir = dir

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

// A generator keeps its own module when each pattern it writes is below the module's directory.
func TestWithin(t *testing.T) {
	for _, tt := range []struct {
		patterns []string
		want     bool
	}{
		{[]string{lock}, true},
		{[]string{lock, dir + "/**/*.go"}, true},
		{[]string{lock, "advisories.json"}, false},
		{[]string{"**/lock.json"}, false},
		{[]string{dir + "-other/lock.json"}, false},
		{[]string{dir + "/../other/lock.json"}, false},
		{nil, false},
	} {
		if got := outside.Within(tt.patterns, dir); got != tt.want {
			t.Errorf("Within(%q) = %t, want %t", tt.patterns, got, tt.want)
		}
	}
}

func TestTable(t *testing.T) {
	got := outside.Table([]outside.Module{
		{Name: "a", Checks: []outside.Ended{{Name: controls, Planted: true}, {Name: lint}}},
		{Name: "b", Generators: []outside.Ended{
			{Name: writes, Writes: []string{"x", "y"}},
			{Name: "keep", Keeps: true},
			{Name: "grow", Writes: []string{"x"}, Again: &outside.Ended{Writes: []string{"y", "z"}}},
			{Name: "once", Writes: []string{"x"}, Again: &outside.Ended{Says: "no"}},
			{Name: format, Says: "no\n a|b " + strings.Repeat("é", 300)},
		}},
	})
	for _, want := range []string{
		"| a | 2 | 1 | 0 |", "| b | 0 | 0 | 5 |", "| a | lint | passed |", "| b | lock | writes x, y |",
		"| b | grow | writes x, then again y, z |", "| b | once | writes x, then failed on that |",
		"| b | keep | passed: it writes files of its own module alone |",
		`| b | format | failed: no a\|b ` + strings.Repeat("é", 232) + "… |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the table has no %q:\n%s", want, got)
		}
	}
}

// Every file of the outdated repository has a name inside it and something in it, and the
// text before the first is none of them.
func TestOutdated(t *testing.T) {
	files := outside.Outdated()
	if len(files) == 0 {
		t.Fatal("it has no files")
	}

	for _, f := range files {
		if !filepath.IsLocal(f.Name) || len(f.Data) == 0 {
			t.Errorf("%q has %d bytes", f.Name, len(f.Data))
		}
	}
}
