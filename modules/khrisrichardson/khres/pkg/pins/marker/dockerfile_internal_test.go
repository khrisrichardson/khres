// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"slices"
	"strings"
	"testing"
)

const dockerfile = "a/Dockerfile"

// A value is named by its instruction or its name, within the stage it is in.
func TestReadDockerfile(t *testing.T) {
	const mark = "# pin: " + npm + "\n"

	for contents, want := range map[string]string{
		mark + "ARG A=v1\n":                                            "A",
		mark + "ARG A=v1":                                              "A",
		mark + "arg A=v1\n":                                            "A",
		mark + "ARG A='v1'\n":                                          "A",
		mark + "ARG A=\"v1\"\n":                                        "A",
		mark + "  ARG\tA=v1  \n":                                       "A",
		mark + "ENV A=v1\n":                                            "A",
		mark + "ENV A v1\n":                                            "A",
		"#why\n#pin: " + npm + "\r\nARG A=v1\r\n":                      "A",
		"# syntax=docker/dockerfile:1\n" + mark + "ARG A=v1\n":         "A",
		"# escape=`\n" + mark + "ARG A=v1\n":                           "A",
		"FROM x\n" + mark + "ARG A=v1\n":                               "A",
		"FROM x AS y\n" + mark + "ARG A=v1\n":                          "y.A",
		"FROM x as y\nFROM z\n" + mark + "ARG A=v1\n":                  "A",
		"ENV B=v1 \\\n  " + mark + "  A=v1 \\\n  C=v1\n":               "A",
		"ENV B=v1 \\\n  # A=v1\n  " + mark + "  A=v1\n":                "A",
		"ARG B=xA=v1 \\\n" + mark + " A=v1\n":                          "A",
		"# as in # pin: " + npm + "\nARG B=v1\n" + mark + "ARG A=v1\n": "A",
	} {
		for _, file := range []string{
			dockerfile, "Containerfile", "Dockerfile.dev", "a/dev.Dockerfile", "dev.dockerfile",
		} {
			got, err := Read(file, contents)
			if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Version != v1 {
				t.Errorf("Read(%s, %q) = %+v, %v; want %s", file, contents, got, err, want)
			}
		}
	}

	for _, file := range []string{"Dockerfile.dockerignore", "Dockerfiles", "a.Containerfile"} {
		if got, err := Read(file, mark+"ARG A=v1\n"); err != nil || len(got) != 0 {
			t.Errorf("Read(%s) = %+v, %v; want no pin", file, got, err)
		}
	}
}

// An image is pinned where a stage builds on it and where a file is copied from it.
func TestReadDockerfileImage(t *testing.T) {
	const (
		mark  = "# pin: pkg:oci/x?repository_url=ghcr.io/o/x\n"
		image = "ghcr.io/o/x:v1@sha256:" + sha256Hex
	)

	for contents, want := range map[string]string{
		mark + "FROM " + image + "\n":                              "FROM",
		mark + "FROM " + image + " AS y\n":                         "y.FROM",
		mark + "FROM --platform=$BUILDPLATFORM " + image + "\n":    "FROM",
		"FROM x\n" + mark + "COPY --from=" + image + " /a /b\n":    "COPY",
		"FROM x\n" + mark + "COPY --link --from=" + image + " a b": "COPY",
	} {
		got, err := Read(dockerfile, contents)
		if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Digest != sha256Hex {
			t.Errorf("Read(%q) = %+v, %v; want %s", contents, got, err, want)
		}
	}
}

// A marker that stands above no value of its own is refused by its line, never skipped.
func TestReadDockerfileRefuses(t *testing.T) {
	const mark = "# pin: " + npm + "\n"

	for contents, line := range map[string]string{
		"ARG A=v1 " + mark:                               "1",
		"RUN a=v1 " + mark:                               "1",
		"FROM x\nRUN <<E\na=v1 " + mark + "E\n":          "3",
		"FROM x\nRUN <<E\n" + mark + "a=v1\nE\n":         "3",
		"FROM x\nCOPY <<E /a\n" + mark + "ARG A=v1\nE\n": "3",
		"ARG A=v1\n" + mark:                              "2",
		mark + "\nARG A=v1\n":                            "1",
		mark + "# why\nARG A=v1\n":                       "1",
		mark + mark + "ARG A=v1\n":                       "1",
		mark + "ARG A=v1 B=v1\n":                         "1",
		mark + "ARG A\n":                                 "1",
		mark + "ARG A=\n":                                "1",
		mark + "ARG A=\"\"\n":                            "1",
		mark + "ARG A=v$B\n":                             "1",
		mark + "ARG A=v'1'\n":                            "1",
		mark + "ARG A=\\v1\n":                            "1",
		mark + "ARG A=v\\\n1\n":                          "1",
		mark + "ENV A v1 v2\n":                           "1",
		mark + "LABEL A=v1\n":                            "1",
		mark + "RUN install tool@v1\n":                   "1",
		mark + "ONBUILD ARG A=v1\n":                      "1",
		mark + "# syntax=docker/dockerfile:v1\nFROM x\n": "1",
		"# pin: x\nARG A=v1\n":                           "1",
		"# pin: " + npm + " # kpt-set: ${y}\nARG A=v1\n": "1",
	} {
		got, err := Read(dockerfile, contents)
		if err == nil || !strings.HasPrefix(err.Error(), dockerfile+": line "+line+": ") {
			t.Errorf("Read(%q) = %+v, %v; want it refused by line %s", contents, got, err, line)
		}
	}

	got, err := Read(dockerfile, mark+"FROM x\nENV A\n")
	if err == nil || !strings.Contains(err.Error(), "line 3: ") {
		t.Errorf("Read of what is no Dockerfile = %+v, %v; want an error that names line 3", got, err)
	}
}

// A version moves where it stands with its digest, and every other byte of the file stays.
func TestWriteDockerfile(t *testing.T) {
	const image, mark = "ghcr.io/o/x:", "\t# pin: pkg:oci/x?repository_url=ghcr.io/o/x \r\n"

	for _, around := range [][2]string{
		{"FROM --platform=é ", " AS é"},
		{"COPY --from=", " /a /b"},
		{"ARG A=", ""},
		{"ENV A=\"", "\" \\\n  B=2"},
		{"ENV A=é \\\n" + mark + " B='", "'"},
	} {
		of := func(version, digest string) string {
			above := mark
			if strings.Contains(around[0], mark) {
				above = ""
			}

			return "# é " + image + v1 + "\nFROM " + image + v1 + "\n" + above + "  " + around[0] +
				image + version + "@sha256:" + digest + around[1] + "\nRUN echo " + image + v1 + "\n"
		}
		was := of(v1, sha256Hex)

		pins, err := Read(dockerfile, was)
		if err != nil || len(pins) != 1 {
			t.Fatalf("Read(%q) = %+v, %v; want one pin", was, pins, err)
		}

		moved := move(t, dockerfile, was, pins[0].Line, "v2", newSha256)
		if got, err := Write(dockerfile, was, []Pin{moved}); err != nil || got != of("v2", newSha256) {
			t.Errorf("Write = %q, %v; want %q", got, err, of("v2", newSha256))
		}
	}
}

// A version that the build would read as something else is not written.
func TestWriteDockerfileRefuses(t *testing.T) {
	for _, contents := range []string{"ARG A=v1", "ENV A 'v1'", "ENV A=\"v1\""} {
		contents = "# pin: " + npm + "\n" + contents + "\nARG B=1\n"

		for _, version := range []string{"v2'", "v2\"", "$v2", "v2 B=3", `v2\`, "v2\nARG C=1"} {
			moved := move(t, dockerfile, contents, 2, version, "")

			got, err := Write(dockerfile, contents, []Pin{moved})
			if err == nil {
				t.Errorf("Write of %q in %q = %q; want it refused", version, contents, got)
			}
		}
	}
}

// An image or a value that a digest fixes is found where it has no marker.
func TestUnmarkedDockerfile(t *testing.T) {
	const fixed = "ghcr.io/o/x:v1@sha256:" + sha256Hex

	got, err := Unmarked(dockerfile, "ARG A="+fixed+"\nFROM "+fixed+" AS y\n"+
		"# pin: pkg:oci/x?repository_url=ghcr.io/o/x\nFROM "+fixed+"\nCOPY --from=y /a /b\n"+
		"COPY --from="+fixed+" /a /b\n")
	want := []Value{{Line: 1, Text: fixed}, {Line: 2, Text: fixed}, {Line: 6, Text: fixed}}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Unmarked = %+v, %v; want %+v", got, err, want)
	}
}
