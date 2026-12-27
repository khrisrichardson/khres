// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marked

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

const (
	was      = "1.0.0"
	goFile   = "a/pinned.go"
	yamlFile = "b/env.yaml"
	npmLine  = "TOOL: 1.0.0 # pin: pkg:npm/tool"
	toolURL  = "https://www.npmjs.com/package/tool"
	talosURL = "https://github.com/siderolabs/talos.git"
	filePurl = "pkg:github/o/tool?file_name=tool-v*.zip"
	fileURL  = "https://github.com/o/tool/releases/latest/download/tool-v*.zip"
	moved    = "2.0.0"
)

// oldCommit and newCommit are commits, and digest a file's.
var (
	oldCommit, newCommit = strings.Repeat("a", 40), strings.Repeat("b", 40)
	digest               = strings.Repeat("c", 64)
)

// workspace returns a tree with the pins of a Go file, one that no setter names, one of a
// file its purl names by a pattern and two of one package at two versions, and those of a
// YAML file, one with a setter.
func workspace() tree.Files {
	return tree.Files{
		goFile: "package a\n\nconst (\n\tnext = \"v1.15.0@sha1:" + oldCommit +
			"\" // pin: pkg:github/siderolabs/talos#cmd/talosctl\n" +
			"\tgoVersion = \"1.27.5\" // pin: pkg:golang/go\n" +
			"\told = \"1.0.0\" // pin: pkg:npm/tool\n" +
			"\tfile = \"v1.0.0@sha256:" + digest + "\" // pin: " + filePurl + "\n" +
			"\tolder = \"0.9.0\" // pin: pkg:npm/tool\n)\n",
		yamlFile: npmLine + "\nSET: 1.0.0 # pin: pkg:npm/tool # kpt-set: ${" + toolURL + "}\n",
	}
}

// standInsFor returns the marked pins of files, and their stand-ins.
func standInsFor(t *testing.T, files tree.Files) ([]Pin, *StandIns) {
	t.Helper()

	pins, err := Read(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	s, err := StandInsOf(t.Context(), files, pins)
	if err != nil {
		t.Fatal(err)
	}

	return pins, s
}

// Each file has one stand-in, with the pins only a marker names, each once and with the
// setter it would have. One no setter names is left out, and says why.
func TestStandInsOf(t *testing.T) {
	pins, s := standInsFor(t, workspace())

	want := map[string]string{
		goFile + standInSuffix: `pin1: "v1.15.0@sha1:` + oldCommit +
			`" # pin: pkg:github/siderolabs/talos # kpt-set: ${` + talosURL + "}@sha1:${" + talosURL +
			"?ref/hash/string}\n" +
			`pin2: "1.0.0" # pin: pkg:npm/tool # kpt-set: ${` + toolURL + "}\n" +
			`pin3: "v1.0.0@sha256:` + digest + `" # pin: ` + filePurl +
			` # kpt-set: ${` + fileURL + "}\n" +
			`pin3File: "tool-v1.0.0.zip" # kpt-set: ${` + fileURL + "?asset}\n" +
			`pin4: "0.9.0" # pin: pkg:npm/tool # kpt-set: ${` + toolURL + "}\n",
		yamlFile + standInSuffix: `pin1: "1.0.0" # pin: pkg:npm/tool # kpt-set: ${` + toolURL + "}\n",
	}
	if !maps.Equal(s.Files, want) {
		t.Errorf("Files = %q; want %q", s.Files, want)
	}

	for i, want := range []string{
		talosURL, "", toolURL, fileURL, toolURL, toolURL, toolURL,
	} {
		got, err := pins[i].LookupSetter()
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%s, line %d: LookupSetter = %q, %v; want %q", pins[i].File, pins[i].Line, got, err,
				want)
		}
	}

	if got := s.SourceOf(goFile + standInSuffix); got != goFile {
		t.Errorf("SourceOf = %s; want %s", got, goFile)
	}

	if got := s.SourceOf(yamlFile); got != yamlFile {
		t.Errorf("SourceOf = %s; want %s", got, yamlFile)
	}

	if got := s.Said("no tag in " + goFile + standInSuffix); got != "no tag in "+goFile {
		t.Errorf("Said = %s; want it to name %s", got, goFile)
	}
}

// A workspace whose pins all have setters has no stand-in.
func TestStandInsOfNone(t *testing.T) {
	_, s := standInsFor(t, tree.Files{yamlFile: npmLine + " # kpt-set: ${" + toolURL + "}\n"})
	if len(s.Files) != 0 {
		t.Errorf("Files = %q; want none", s.Files)
	}
}

// A stand-in never takes the place of a file.
func TestStandInsOfTaken(t *testing.T) {
	files := workspace()
	files[goFile+standInSuffix] = "a: 1\n"

	pins, err := Read(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	if s, err := StandInsOf(t.Context(), files, pins); err == nil ||
		!strings.Contains(err.Error(), goFile+standInSuffix) {
		t.Errorf("StandInsOf = %+v, %v; want an error that names the file", s, err)
	}
}

// Each pin moves as its own line of the stand-in did, by which it is told from another
// of its package, and the rest of it stays.
func TestMove(t *testing.T) {
	pins, s := standInsFor(t, workspace())
	after := tree.Files{}

	for name, contents := range s.Files {
		written, _, err := setters.Default.Write(contents, map[string]string{
			talosURL: "v1.16.0", talosURL + "?ref/hash/string": newCommit,
		})
		if err != nil {
			t.Fatal(err)
		}

		after[name] = strings.Replace(written, `"0.9.0"`, `"`+moved+`"`, 1)
	}

	stood := slices.Clone(pins)

	if err := s.Move(t.Context(), after, pins); err != nil {
		t.Fatal(err)
	}

	values := []string{
		"v1.16.0@sha1:" + newCommit, "1.27.5", was, "v1.0.0@sha256:" + digest, moved, was, was,
	}
	for i := range pins {
		if got := pins[i].Value(); got != values[i] {
			t.Errorf("%s, line %d: %s; want %s", pins[i].File, pins[i].Line, got, values[i])
		}

		if is, at := &pins[i], &stood[i]; is.File != at.File || is.Line != at.Line ||
			is.Purl != at.Purl {
			t.Errorf("%+v; want it where %+v was", pins[i].Pin, stood[i].Pin)
		}
	}
}

// A stand-in whose pins do not line up with those it was made of moves none.
func TestMoveRefuses(t *testing.T) {
	name := yamlFile + standInSuffix
	line := `pin1: "1.0.0" # pin: pkg:npm/tool` + "\n"

	for title, contents := range map[string]string{
		"a pin lost":        "a: 1\n",
		"a pin added":       line + strings.Replace(line, "pin1", "pin2", 1),
		"another key":       strings.Replace(line, "pin1", "pin2", 1),
		"another package":   strings.Replace(line, "npm/tool", "npm/other", 1),
		"no marker to read": strings.Replace(line, "pkg:npm/tool", "tool", 1),
	} {
		pins, s := standInsFor(t, tree.Files{yamlFile: npmLine + "\n"})
		if err := s.Move(t.Context(), tree.Files{name: contents}, pins); err == nil {
			t.Errorf("%s: Move = nil, with %+v; want an error", title, pins)
		}
	}

	pins, s := standInsFor(t, tree.Files{yamlFile: npmLine + "\n"})
	if err := s.Move(t.Context(), tree.Files{}, pins); err == nil {
		t.Error("Move without the stand-in = nil; want an error")
	}
}
