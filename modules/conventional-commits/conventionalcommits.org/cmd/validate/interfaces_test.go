// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

const (
	// name is the name of the module the tests change, and tool its directory.
	name = "tool"
	tool = "modules/" + name
	// previous is the newest release before the changes of a test.
	previous = "v0.2.0"
	// pinnedThen and pinnedNow are what a setter of tool writes at previous
	// and now.
	pinnedThen, pinnedNow = "v1.2.3", "v1.3.0"
)

// pinsOf returns the pin of tool's env.yaml whose setter writes value.
func pinsOf(t *testing.T, value string) []pins.Pin {
	t.Helper()

	line := "  version: " + value + " # kpt-set: ${https://github.com/example/tool.git}"

	ps, ok := pins.Parse(line)
	if !ok || len(ps) != 1 {
		t.Fatalf("pins.Parse(%q) = %v, %v", line, ps, ok)
	}

	ps[0].File = tool + "/env.yaml"

	return ps
}

// TestSetterMoved checks that a default changes as a pin of its module moved
// it only when the move gives the whole new value, and that a pin of another
// module, or a value no setter moved, does not.
func TestSetterMoved(t *testing.T) {
	moved := setterMoved(pinsOf(t, pinnedThen), pinsOf(t, pinnedNow))

	for _, c := range []struct {
		dir, was, is string
		want         bool
	}{
		{tool, `"` + pinnedThen + `"`, `"` + pinnedNow + `"`, true},
		{tool, `"tool@` + pinnedThen + `"`, `"tool@` + pinnedNow + `"`, true},
		{tool, `"` + pinnedThen + `"`, `"v1.4.0"`, false},
		{tool, `"."`, `"src"`, false},
		{"modules/other", `"` + pinnedThen + `"`, `"` + pinnedNow + `"`, false},
	} {
		if got := moved(c.dir, c.was, c.is); got != c.want {
			t.Errorf("moved(%q, %s, %s) = %v, want %v", c.dir, c.was, c.is, got, c.want)
		}
	}
}

// TestJudge checks the controls end to end: a removed argument, or a changed
// default no setter wrote, fails unless HEAD's message is marked breaking; a
// new optional argument, or a moved pin, passes unmarked; and a break HEAD's
// parent already shows passes unmarked.
func TestJudge(t *testing.T) {
	moved := setterMoved(pinsOf(t, pinnedThen), pinsOf(t, pinnedNow))

	run := func(args ...compatibility.Arg) []compatibility.Module {
		return []compatibility.Module{{Name: name, Dir: tool, Objects: []compatibility.Object{{
			Name: "Tool", Functions: []compatibility.Function{{Name: "Run", Args: args}},
		}}}}
	}

	optional := compatibility.Type{Name: "String", Optional: true}
	path := compatibility.Arg{Name: "path", Type: optional, Default: `"."`}
	version := compatibility.Arg{Name: "version", Type: optional, Default: `"` + pinnedThen + `"`}
	base := run(path, version)

	src, pinned := path, version
	src.Default, pinned.Default = `"src"`, `"`+pinnedNow+`"`
	quiet := compatibility.Arg{
		Name: "quiet", Type: compatibility.Type{Name: "Boolean", Optional: true},
	}

	const (
		unmarked = "feat(tool): drop path\n\nSigned-off-by: A <a@example.com>"
		marked   = "feat(tool)!: drop path\n\nSigned-off-by: A <a@example.com>"
		footer   = "feat(tool): drop path\n\nBREAKING CHANGE: path is gone"
	)

	for _, c := range []struct {
		name         string
		parent, head []compatibility.Module
		message      string
		fails        bool
	}{
		{"a removed argument, unmarked", base, run(version), unmarked, true},
		{"a removed argument, marked with !", base, run(version), marked, false},
		{"a removed argument, marked with a footer", base, run(version), footer, false},
		{"a break the parent shows, unmarked", run(version), run(version), unmarked, false},
		{"a new optional argument", base, run(path, version, quiet), unmarked, false},
		{"a changed default no setter writes", base, run(src, version), unmarked, true},
		{"a moved pin", base, run(path, pinned), unmarked, false},
	} {
		before := compatibility.Compare(base, c.parent, moved)
		now := compatibility.Compare(base, c.head, moved)

		if err := judge(previous, c.message, before, now); (err != nil) != c.fails {
			t.Errorf("%s: judge() = %v, want failure %v", c.name, err, c.fails)
		}
	}
}

// TestJudgeNames checks that each break HEAD makes is named, with the newest
// release, and that a break its parent showed is not.
func TestJudgeNames(t *testing.T) {
	const removed = "the argument was removed"

	old := compatibility.Break{Module: name, Path: "Tool.Run(args)", Change: removed}
	added := compatibility.Break{Module: name, Path: "Tool.Run(path)", Change: removed}

	err := judge(previous, "fix: a bug",
		[]compatibility.Break{old}, []compatibility.Break{old, added})
	if err == nil || !strings.Contains(err.Error(), previous) ||
		!strings.Contains(err.Error(), added.String()) ||
		strings.Contains(err.Error(), old.String()) {
		t.Errorf("judge() = %v, want %s alone named, with %s", err, added, previous)
	}
}

// TestTypeName checks how a list type is named: by its element, which ends in
// ! when it may not be null.
func TestTypeName(t *testing.T) {
	list := typeJSON{Optional: true}
	list.AsList = &struct {
		ElementTypeDef typeJSON `json:"elementTypeDef"`
	}{ElementTypeDef: typeJSON{Name: "String"}}

	if got := list.typ(); got != (compatibility.Type{Name: "[String!]", Optional: true}) {
		t.Errorf("typ() = %+v, want an optional [String!]", got)
	}
}
