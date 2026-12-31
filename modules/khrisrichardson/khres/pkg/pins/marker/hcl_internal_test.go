// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"slices"
	"strings"
	"testing"
)

const hclFile = "a/main.tf"

// A value is named by its attribute, within the blocks it is in.
func TestReadHCL(t *testing.T) {
	const mark = " # pin: " + npm + "\n"

	for contents, want := range map[string]string{
		"a = \"v1\"" + mark:                                          "a",
		"a = \"v1\"" + strings.TrimSuffix(mark, "\n"):                "a",
		"a = \"v1\" # why" + mark:                                    "a",
		"a = \"v1\" // pin: " + npm + "\n":                           "a",
		"a = \"v1\" // why // pin: " + npm + "\n":                    "a",
		"a = \"v1\" # pin: " + npm + "\r\nb = \"1\"\r\n":             "a",
		"a = 1\nb = true\nc = \"v1\"" + mark:                         "c",
		"v \"x\" {\n  a = \"v1\"" + mark + "}\n":                     "v.x.a",
		"v \"x\" \"y\" {\n  w {\n    a = \"v1\"" + mark + "  }\n}\n": "v.x.y.w.a",
		"a = [\n  \"v0\", # why\n  \"v1\"," + mark + "]\n":           "a[1]",
		"a = { \"b\" = { c = \"v1\" } }" + mark:                      "a.b.c",
		"v { a = \"v1\" }" + mark:                                    "v.a",
		"# as in a = \"v1\"" + mark + "a = \"v1\"" + mark:            "a",
		"/* why */ a = /* é */ \"v1\"" + mark:                        "a",
		"b = <<E\nv0 # pin: " + npm + "\nE\na = \"v1\"" + mark:       "a",
		"b = \"x # pin: " + npm + "\"\na = \"v1\"" + mark:            "a",
	} {
		for _, file := range []string{hclFile, "a.hcl", "a.tofu", "a.auto.tfvars"} {
			got, err := Read(file, contents)
			if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Version != v1 {
				t.Errorf("Read(%s, %q) = %+v, %v; want %s", file, contents, got, err, want)
			}
		}
	}
}

// A marker that stands beside no string of its own is refused by its line, never skipped.
func TestReadHCLRefuses(t *testing.T) {
	const mark = "# pin: " + npm + "\n"

	for contents, line := range map[string]string{
		mark + "a = \"v1\"\n":                             "1",
		"a = \"v1\"\n" + mark:                             "2",
		"v \"v1\" { " + mark + "}\n":                      "1",
		"a = [\"v1\", \"v1\"] " + mark:                    "1",
		"a = \"\" " + mark:                                "1",
		"a = 1 " + mark:                                   "1",
		"a = b " + mark:                                   "1",
		"a = \"v${b}\" " + mark:                           "1",
		"a = \"v%{ if b }1%{ endif }\" " + mark:           "1",
		"a = \"v\\u0031\" " + mark:                        "1",
		"a = f(\"v1\") " + mark:                           "1",
		"a = b ? \"v1\" : \"v2\" " + mark:                 "1",
		"a = (\"v1\") " + mark:                            "1",
		"a = <<E\nv1\nE\n" + mark:                         "4",
		"a = \"v1\" /* pin: " + npm + " */\n":             "1",
		"a = \"v1\" # pin: x\n":                           "1",
		"a = \"v1\" # pin: " + npm + " # kpt-set: ${y}\n": "1",
		"a =\nb = \"v1\" " + mark:                         "1",
	} {
		got, err := Read(hclFile, contents)
		if err == nil || !strings.HasPrefix(err.Error(), hclFile+": line "+line+": ") {
			t.Errorf("Read(%q) = %+v, %v; want it refused by line %s", contents, got, err, line)
		}
	}
}

// A version moves where it stands with its digest, and every other byte of the file stays.
func TestWriteHCL(t *testing.T) {
	const image = "ghcr.io/o/x:"

	for _, mark := range []string{
		" # why # pin: pkg:oci/x?repository_url=ghcr.io/o/x\t\r\n",
		"// pin: pkg:oci/x?repository_url=ghcr.io/o/x // why\n",
	} {
		of := func(version, digest string) string {
			return "# é\nb = \"" + image + v1 + "\"\n/* é */ a = [{ é = \"" + image + version +
				"@sha256:" + digest + "\" }]" + mark + "c = \"" + image + v1 + "\"\n"
		}
		was := of(v1, sha256Hex)
		moved := move(t, hclFile, was, 3, "v2", newSha256)

		if got, err := Write(hclFile, was, []Pin{moved}); err != nil || got != of("v2", newSha256) {
			t.Errorf("Write = %q, %v; want %q", got, err, of("v2", newSha256))
		}
	}
}

// A version that HCL would read as something else is not written.
func TestWriteHCLRefuses(t *testing.T) {
	const contents = "a = \"v1\" # pin: " + npm + "\n"

	for _, version := range []string{"2\"", "v${2}", "v%{2}", `v\2`, "v2\nb = 1"} {
		moved := move(t, hclFile, contents, 1, version, "")

		if got, err := Write(hclFile, contents, []Pin{moved}); err == nil {
			t.Errorf("Write of %q = %q; want it refused", version, got)
		}
	}
}

// A value that a digest fixes is found where it has no marker.
func TestUnmarkedHCL(t *testing.T) {
	const fixed = "ghcr.io/o/x:v1@sha256:" + sha256Hex

	got, err := Unmarked(hclFile, "a = \""+fixed+"\"\nb {\n  c = [\""+fixed+"\"]\n}\nd = \""+fixed+
		"\" # pin: pkg:oci/x?repository_url=ghcr.io/o/x\ne = \"v1\"\n")
	want := []Value{{Line: 1, Text: fixed}, {Line: 3, Text: fixed}}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Unmarked = %+v, %v; want %+v", got, err, want)
	}
}
