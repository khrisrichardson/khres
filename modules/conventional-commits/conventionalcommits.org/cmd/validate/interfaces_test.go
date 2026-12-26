// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/breaking"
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

// TestReformed checks that a tool pinned in another form, from source to its
// release's files or back, still moves the defaults that hold its version, and
// no others, and that pins which do not tell what moved excuse nothing.
func TestReformed(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	source := func(version string) string {
		return "TOOL_GIT: " + version + "@sha1:" + a[:40] + " # pin: pkg:github/example/tool\n"
	}
	file := func(arch, version string) string {
		return "TOOL_" + arch + ": " + version + "@sha256:" + b +
			" # pin: pkg:github/example/tool?file_name=tool-" + arch + "\n"
	}
	image := func(key, repository, version string) string {
		return key + ": " + version + " # pin: pkg:oci/t?repository_url=ghcr.io/" + repository + "\n"
	}
	files := func(version string) string { return file("amd64", version) + file("arm64", version) }

	for name, c := range map[string]struct {
		then, now, was, is string
		want               bool
	}{
		"source to files": {source(pinnedThen), files(pinnedNow), pinnedThen, pinnedNow, true},
		"files to source": {files(pinnedThen), source(pinnedNow), pinnedThen, pinnedNow, true},
		"inside a default": {
			source(pinnedThen), files(pinnedNow),
			`"ghcr.io/example/tool:` + pinnedThen + `"`, `"ghcr.io/example/tool:` + pinnedNow + `"`, true,
		},
		"another version": {source(pinnedThen), files(pinnedNow), pinnedThen, "v1.4.0", false},
		"another default": {source(pinnedThen), files(pinnedNow), "v3.7.4", "v3.7.5", false},
		"the digest":      {source(pinnedThen), files(pinnedNow), a[:40], b, false},
		"two versions now": {
			source(pinnedThen), file("amd64", "v1.4.0") + file("arm64", pinnedNow),
			pinnedThen, pinnedNow, false,
		},
		"two versions then": {
			file("amd64", "v1.2.2") + file("arm64", pinnedThen), source(pinnedNow),
			pinnedThen, pinnedNow, false,
		},
		"a pin that stays beside a new one": {
			file("amd64", pinnedThen), file("amd64", pinnedThen) + file("arm64", pinnedNow),
			pinnedThen, pinnedNow, false,
		},
		"an image of another repository": {
			image("A", "o/one", pinnedThen), image("B", "o/two", pinnedNow),
			pinnedThen, pinnedNow, false,
		},
		"two packages at one version": {
			source(pinnedThen) + strings.ReplaceAll(source(pinnedThen), "tool", "other"),
			files(pinnedNow) + strings.ReplaceAll(file("amd64", "v1.4.0"), "/tool", "/other"),
			pinnedThen, pinnedNow, false,
		},
		"two packages at one version, the other": {
			source(pinnedThen) + strings.ReplaceAll(source(pinnedThen), "tool", "other"),
			files(pinnedNow) + strings.ReplaceAll(file("amd64", "v1.4.0"), "/tool", "/other"),
			pinnedThen, "v1.4.0", false,
		},
		"a package no longer pinned": {source(pinnedThen), "", pinnedThen, pinnedNow, false},
	} {
		read := func(dir, contents string) []marker.Pin {
			ps, err := marker.Read(dir+"/env.yaml", contents)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}

			return ps
		}

		moved := setterMoved(read(tool, c.then), read(tool, c.now))
		if got := moved(tool, c.was, c.is); got != c.want {
			t.Errorf("%s: moved(%s, %s) = %v, want %v", name, c.was, c.is, got, c.want)
		}

		// Of another module, then or now, the pins tell nothing of this one.
		for _, moved := range []compatibility.SetterMoved{
			setterMoved(read("modules/other", c.then), read(tool, c.now)),
			setterMoved(read(tool, c.then), read("modules/other", c.now)),
		} {
			if moved(tool, c.was, c.is) {
				t.Errorf("%s: the pins of another module excused a default", name)
			}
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

		run := outcome.NewRun(daggerInterfaces, "test")
		outcome.Reported(run, outcome.KindDirectory, tool)
		breaking.Judge(run, &breaking.History{Previous: previous, Message: c.message}, before, now)

		if got := outcome.Of(run); (got == outcome.Findings) != c.fails ||
			(!c.fails && got != outcome.Clean) {
			t.Errorf("%s: Judge() gives %v, want findings %v", c.name, got, c.fails)
		}
	}
}
