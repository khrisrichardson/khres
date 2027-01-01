// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"slices"
	"strings"
	"testing"
)

const unitFile = "a/b.container"

// A value is named by its section and its setting, and a variable by its name too.
func TestReadUnit(t *testing.T) {
	const (
		mark     = "# pin: " + npm + "\n"
		setting  = "A.B"
		variable = "A.Environment.B"
	)

	for contents, want := range map[string]string{
		"[A]\n" + mark + "B=v1\n":                                setting,
		"[A]\n" + mark + "B=v1":                                  setting,
		"[A]\n" + mark + "B = v1 \n":                             setting,
		"[A]\n; pin: " + npm + "\r\nB=v1\r\n":                    setting,
		"[A]\n# why\n#pin: " + npm + " # why\nB=v1\n":            setting,
		"[A]\nB=v0\nB=v1\n[C]\n" + mark + "B=v1\n":               "C.B",
		"[A]\nB=x \\\n  y\n" + mark + "C=v1\n":                   "A.C",
		"[A]\nB=\n" + mark + "B=v1\n":                            setting,
		"[A]\n# not C=v1\n" + mark + "B=v1\n":                    setting,
		"[A]\n" + mark + "Environment=B=v1\n":                    variable,
		"[A]\n" + mark + "Environment=\"B=v1\"\n":                variable,
		"[A]\n" + mark + "Environment='B=v1'\n":                  variable,
		"[A]\n# as in # pin: " + npm + "\nC=1\n" + mark + "B=v1": setting,
	} {
		for _, file := range []string{
			unitFile, "b.service", "a@.service", "b.service.d/c.conf", "a/b.container.d/c.conf",
		} {
			got, err := Read(file, contents)
			if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Version != v1 {
				t.Errorf("Read(%s, %q) = %+v, %v; want %s", file, contents, got, err, want)
			}
		}
	}

	for _, file := range []string{"b.conf", "service", "a.service.d/b.txt", "a.service/b.conf"} {
		if got, err := Read(file, "[A]\n"+mark+"B=v1\n"); err != nil || len(got) != 0 {
			t.Errorf("Read(%s) = %+v, %v; want no pin", file, got, err)
		}
	}
}

// A marker that stands above no value of its own is refused by its line, never skipped.
func TestReadUnitRefuses(t *testing.T) {
	const mark = "# pin: " + npm + "\n"

	for contents, line := range map[string]string{
		"[A]\nB=v1 " + mark:                             "2",
		"[A]\nB=v1\n" + mark:                            "3",
		mark + "[A]\nB=v1\n":                            "1",
		"[A]\n" + mark + "\nB=v1\n":                     "2",
		"[A]\n" + mark + "; why\nB=v1\n":                "2",
		"[A]\n" + mark + "B=\n":                         "2",
		"[A]\n" + mark + "B=a v1\n":                     "2",
		"[A]\n" + mark + "B=v%i\n":                      "2",
		"[A]\n" + mark + "B=v$C\n":                      "2",
		"[A]\n" + mark + "B=\"v1\"\n":                   "2",
		"[A]\n" + mark + "B=v\\\n1\n":                   "2",
		"[A]\n" + mark + "Environment=B=v1 C=v1\n":      "2",
		"[A]\n" + mark + "Environment=\"B=v1 C\"\n":     "2",
		"[A]\n" + mark + "Environment=B=\"v1\"\n":       "2",
		"[A]\n" + mark + "Environment=B=\n":             "2",
		"[A]\n" + mark + "Environment=B\n":              "2",
		"[A]\n# pin: x\nB=v1\n":                         "2",
		"[A]\n; pin: " + npm + " # kpt-set: ${y}\nB=v1": "2",
	} {
		got, err := Read(unitFile, contents)
		if err == nil || !strings.HasPrefix(err.Error(), unitFile+": line "+line+": ") {
			t.Errorf("Read(%q) = %+v, %v; want it refused by line %s", contents, got, err, line)
		}
	}

	if got, err := Read(unitFile, "[A\n"+mark); err == nil {
		t.Errorf("Read of what is no unit = %+v; want an error", got)
	}
}

// A version moves where it stands with its digest, and every other byte of the file stays.
func TestWriteUnit(t *testing.T) {
	const image, mark = "ghcr.io/o/x:", "\t; pin: pkg:oci/x?repository_url=ghcr.io/o/x \r\n"

	for _, around := range [][2]string{
		{"Image=", ""}, {" Image = ", " "}, {"Environment=É=", ""}, {"Environment=\"É=", "\" "},
	} {
		of := func(version, digest string) string {
			return "# é " + image + v1 + "\n[A]\nImage=" + image + v1 + "\n" + mark + around[0] + image +
				version + "@sha256:" + digest + around[1] + "\nExec=é " + image + v1 + "\n"
		}
		was := of(v1, sha256Hex)
		moved := move(t, unitFile, was, 5, "v2", newSha256)

		if got, err := Write(unitFile, was, []Pin{moved}); err != nil || got != of("v2", newSha256) {
			t.Errorf("Write = %q, %v; want %q", got, err, of("v2", newSha256))
		}
	}
}

// A version that systemd would read as something else is not written.
func TestWriteUnitRefuses(t *testing.T) {
	for _, contents := range []string{"B=v1", "Environment=B=v1", "Environment=\"B=v1\""} {
		contents = "[A]\n# pin: " + npm + "\n" + contents + "\nC=1\n"

		for _, version := range []string{"3'", "3\"", "$3", "v%3", "3 D=1", `3\`, "3\nD=1"} {
			moved := move(t, unitFile, contents, 3, version, "")

			if got, err := Write(unitFile, contents, []Pin{moved}); err == nil {
				t.Errorf("Write of %q in %q = %q; want it refused", version, contents, got)
			}
		}
	}
}

// A value that a digest fixes is found where it has no marker.
func TestUnmarkedUnit(t *testing.T) {
	const fixed = "ghcr.io/o/x:v1@sha256:" + sha256Hex

	got, err := Unmarked(unitFile, "[A]\nImage="+fixed+"\nEnvironment=B="+fixed+" C=1\n"+
		"# pin: pkg:oci/x?repository_url=ghcr.io/o/x\nImage="+fixed+"\nTag=v1\n")
	want := []Value{{Line: 2, Text: fixed}, {Line: 3, Text: fixed}}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Unmarked = %+v, %v; want %+v", got, err, want)
	}
}
