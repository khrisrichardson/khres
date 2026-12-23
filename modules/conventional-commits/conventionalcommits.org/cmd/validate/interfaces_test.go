// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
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

// pinsOf returns the pin of tool's env.yaml that holds value.
func pinsOf(t *testing.T, value string) []marker.Pin {
	t.Helper()

	ps, err := marker.Read(tool+"/env.yaml", "version: "+value+" # pin: pkg:github/example/tool\n")
	if err != nil {
		t.Fatal(err)
	}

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

// TestPartsMoved checks that a default may hold a pin's whole value or its tag
// or its digest, and that two versions of one package move apart.
func TestPartsMoved(t *testing.T) {
	const env = "%s:\n  T: %s@sha256:%s # pin: pkg:oci/t?repository_url=ghcr.io/o/t\n" +
		"  N: %s # pin: pkg:oci/t?repository_url=ghcr.io/o/t\n"

	// nextThen starts with the version the other key pins.
	const nextThen = pinnedThen + "-rc.1"

	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)

	read := func(root, tag, digest, next string) []marker.Pin {
		ps, err := marker.Read(tool+"/env.yaml", fmt.Sprintf(env, root, tag, digest, next))
		if err != nil {
			t.Fatal(err)
		}

		return ps
	}

	// The keys above a pin's own may change.
	moved := setterMoved(read("x", pinnedThen, a, nextThen), read("y", pinnedNow, b, "v2.1.0"))

	for _, c := range []struct {
		was, is string
		want    bool
	}{
		{"ghcr.io/o/t:" + pinnedThen + "@sha256:" + a, "ghcr.io/o/t:" + pinnedNow + "@sha256:" + b, true},
		{pinnedThen, pinnedNow, true},
		{"sha256:" + a, "sha256:" + b, true},
		{nextThen, "v2.1.0", true},
		{pinnedThen, "v2.1.0", false},
		{pinnedThen + "@sha256:" + a, pinnedNow + "@sha256:" + a, false},
	} {
		if got := moved(tool, c.was, c.is); got != c.want {
			t.Errorf("moved(%s, %s) = %v, want %v", c.was, c.is, got, c.want)
		}
	}

	if setterMoved(nil, read("x", pinnedNow, b, "v2.1.0"))(tool, pinnedThen, pinnedNow) {
		t.Error("a release with no markers excused a default")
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

		run := outcome.NewRun(daggerInterfaces, "test")
		outcome.Reported(run, outcome.KindDirectory, tool)
		judge(run, previous, c.message, before, now)

		if got := outcome.Of(run); (got == outcome.Findings) != c.fails ||
			(!c.fails && got != outcome.Clean) {
			t.Errorf("%s: judge() gives %v, want findings %v", c.name, got, c.fails)
		}
	}
}

// TestJudgeNames checks that each break HEAD makes is named, with the newest
// release, and that a break its parent showed is not.
func TestJudgeNames(t *testing.T) {
	const removed = "the argument was removed"

	old := compatibility.Break{Module: name, Path: "Tool.Run(args)", Change: removed}
	added := compatibility.Break{Module: name, Path: "Tool.Run(path)", Change: removed}

	run := outcome.NewRun(daggerInterfaces, "test")
	judge(run, previous, "fix: a bug",
		[]compatibility.Break{old}, []compatibility.Break{old, added})

	err := outcome.Err(run)
	if err == nil || !strings.Contains(err.Error(), previous) ||
		!strings.Contains(err.Error(), added.String()) ||
		strings.Contains(err.Error(), old.String()) {
		t.Errorf("judge() = %v, want %s alone named, with %s", err, added, previous)
	}
}

// TestUnreleased checks how a repository with no release is judged: with no
// tag at all it passes, noting that nothing was compared; with tags matching
// none of the release pattern it cannot run, naming the pattern.
func TestUnreleased(t *testing.T) {
	for _, c := range []struct {
		name string
		tags []string
		want outcome.Outcome
	}{
		{"no tag at all", nil, outcome.Clean},
		{"per-module tags", []string{"tools/foo/v1.0.0"}, outcome.CouldNotRun},
		{"tags without the v", []string{"1.0.0", "1.1.0"}, outcome.CouldNotRun},
	} {
		run := outcome.NewRun(daggerInterfaces, "test")
		if err := unreleased(run, c.tags); err != nil {
			outcome.Failed(run, err)
		}

		got := outcome.Of(run)
		if got != c.want {
			t.Errorf("%s: unreleased() gives %v, want %v", c.name, got, c.want)
		}

		if err := outcome.Err(run); c.want == outcome.CouldNotRun &&
			(err == nil || !strings.Contains(err.Error(), releasePattern)) {
			t.Errorf("%s: outcome.Err() = %v, want %s named", c.name, err, releasePattern)
		}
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
