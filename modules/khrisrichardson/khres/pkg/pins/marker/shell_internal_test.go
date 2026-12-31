// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"slices"
	"strings"
	"testing"
)

const shellFile = "a/install.sh"

// A value is named by its variable, wherever the shell lets it be assigned.
func TestReadShell(t *testing.T) {
	const mark = " # pin: " + npm + "\n"

	for contents, want := range map[string]string{
		"A=v1" + mark:                                          "A",
		"#!/bin/sh\nset -eu\n\nA='v1'" + mark:                  "A",
		"A=\"v1\"" + mark:                                      "A",
		"A=v1 # why" + mark:                                    "A",
		"A=v1 # pin: " + npm + "\r\nB=1\r\n":                   "A",
		"A=v1" + strings.TrimRight(mark, "\n"):                 "A",
		"export A=v1" + mark:                                   "A",
		"readonly A=v1" + mark:                                 "A",
		"A=v1 make" + mark:                                     "A",
		"if true; then\n\tA=v1" + mark + "fi\n":                "A",
		"f() {\n  local A=v1" + mark + "}\nB=1\n":              "f.A",
		"f() { true; }\nA=v1" + mark:                           "A",
		"A=${A:-v1}" + mark:                                    "A",
		"A=\"${A:-v1}\"" + mark:                                "A",
		"A=\"${1-'v1'}\"" + mark:                               "A",
		"A=${B:=v1}" + mark:                                    "A",
		"A=(\n  v0 # why\n  \"v1\"" + mark + ")\n":             "A[1]",
		"A+=(v1)" + mark:                                       "A[0]",
		"# as in A=v1" + mark + "A=v1" + mark:                  "A",
		"cat <<EOF\nB=v0 # pin: " + npm + "\nEOF\nA=v1" + mark: "A",
		"echo 'x # pin: " + npm + "'\nA=v1" + mark:             "A",
	} {
		for _, file := range []string{shellFile, "a.bash"} {
			got, err := Read(file, contents)
			if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Version != v1 {
				t.Errorf("Read(%s, %q) = %+v, %v; want %s", file, contents, got, err, want)
			}
		}
	}
}

// A marker that stands beside no string that a variable is assigned is refused by its line,
// never skipped.
func TestReadShellRefuses(t *testing.T) {
	const mark = "# pin: " + npm + "\n"

	for contents, line := range map[string]string{
		mark + "A=v1\n":             "1",
		"A=v1\n" + mark:             "2",
		"true " + mark:              "1",
		"install tool@v1 " + mark:   "1",
		"A=v1 B=v1 " + mark:         "1",
		"A=(v1 v1) " + mark:         "1",
		"A= " + mark:                "1",
		"A " + mark:                 "1",
		"A='' " + mark:              "1",
		"A=v$B " + mark:             "1",
		"A=\"v$B\" " + mark:         "1",
		"A=v'1' " + mark:            "1",
		"A=$'v1' " + mark:           "1",
		"A=\\v1 " + mark:            "1",
		"A=$(tool version) " + mark: "1",
		"A=${B#v1} " + mark:         "1",
		"A=${B:-v$C} " + mark:       "1",
		"A='\nv1' " + mark:          "2",
		"A=v1 # pin: x\n":           "1",
		"A=v1 # pin: " + npm + " # kpt-set: ${y}\n": "1",
	} {
		got, err := Read(shellFile, contents)
		if err == nil || !strings.HasPrefix(err.Error(), shellFile+": line "+line+": ") {
			t.Errorf("Read(%q) = %+v, %v; want it refused by line %s", contents, got, err, line)
		}
	}

	if got, err := Read(shellFile, "if\n"+mark); err == nil {
		t.Errorf("Read of what is no shell script = %+v; want an error", got)
	}
}

// A version moves where it stands with its digest, and every other byte of the script stays.
func TestWriteShell(t *testing.T) {
	const image, mark = "ghcr.io/o/x:", " # why # pin: pkg:oci/x?repository_url=ghcr.io/o/x\t\n"

	for _, around := range [][2]string{
		{"", ""}, {`"`, `"`}, {"'", "'"}, {"${A:-", "}"}, {`"${A:-`, `}"`}, {`${A:-"`, `"}`}, {"(", ")"},
	} {
		of := func(version, digest string) string {
			return "# é\nB='é' A=1\n\té() { A=" + around[0] + image + version + "@sha256:" + digest +
				around[1] + "; }" + mark + "echo " + image + version + "\n"
		}
		was := of(v1, sha256Hex)
		moved := move(t, shellFile, was, 3, "v2", newSha256)
		want := strings.Replace(of("v2", newSha256), "echo "+image+"v2", "echo "+image+v1, 1)

		if got, err := Write(shellFile, was, []Pin{moved}); err != nil || got != want {
			t.Errorf("Write = %q, %v; want %q", got, err, want)
		}
	}
}

// A version that the shell would read as something else is not written.
func TestWriteShellRefuses(t *testing.T) {
	for _, contents := range []string{"A=v1", "A='v1'", "A=\"v1\"", "A=${A:-v1}"} {
		contents += " # pin: " + npm + "\n"

		for _, version := range []string{"v2'", "v2\"", "$v2", "v2`", "v2}'\" x", `v\2'`} {
			moved := move(t, shellFile, contents, 1, version, "")

			got, err := Write(shellFile, contents, []Pin{moved})
			if err != nil {
				continue
			}

			if read, err := Read(shellFile, got); err != nil || !slices.Equal(read, []Pin{moved}) {
				t.Errorf("Write of %s in %q = %q, which reads as %+v, %v", version, contents, got, read, err)
			}
		}
	}
}

// A value that a digest fixes is found where it has no marker.
func TestUnmarkedShell(t *testing.T) {
	const fixed = "ghcr.io/o/x:v1@sha256:" + sha256Hex

	got, err := Unmarked(shellFile, "A="+fixed+"\nB=${B:-"+fixed+"}\nC="+fixed+
		" # pin: pkg:oci/x?repository_url=ghcr.io/o/x\nD=v1\n")
	want := []Value{{Line: 1, Text: fixed}, {Line: 2, Text: fixed}}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Unmarked = %+v, %v; want %+v", got, err, want)
	}
}
