// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"strings"
	"testing"
)

const (
	v2        = "v2"
	newSha1   = "c70797c53c3f95b091c8395a2908693ac79c6b4c"
	newSha256 = "b2a2ce111a75663c37e64f2c2014f3885ce7bdcc7fce4935cb84aed03ebdf94d"
)

// move returns the pin of file's contents on line, moved to version and digest.
func move(t *testing.T, file, contents string, line int, version, digest string) Pin {
	t.Helper()

	pins, err := Read(file, contents)
	if err != nil {
		t.Fatal(err)
	}

	for i := range pins {
		if p := pins[i]; p.Line == line {
			p.Version, p.Digest = version, digest

			return p
		}
	}

	t.Fatalf("no pin on line %d of %q", line, contents)

	return Pin{}
}

// A pin's version and digest move together where they stand, and every other
// byte of the file stays, whatever its style, its name and its comments.
func TestWrite(t *testing.T) {
	const (
		git     = "pkg:github/o/r"
		image   = "pkg:oci/x?repository_url=ghcr.io/o/x"
		escaped = "pkg:oci/x?repository_url=ghcr.io%2Fo%2Fx"
	)

	for _, tt := range []struct {
		name, file, contents string
		line                 int
		version, digest      string
		old, new             string
	}{
		{
			"a tag and its commit", yamlFile,
			"# why: v1.0.0\nother: v1.0.0\ntool:   v1.0.0@sha1:" + sha1Hex + "  # pin: " + git +
				" # kpt-set: ${y}\nlast: v1.0.0\n",
			3, "v1.10.0", newSha1, "v1.0.0@sha1:" + sha1Hex, "v1.10.0@sha1:" + newSha1,
		},
		{
			"a quoted value", yamlFile, "a: 'v1@sha1:" + sha1Hex + "' # pin: " + git + "\r\n",
			1, v2, newSha1, "v1@sha1:" + sha1Hex, "v2@sha1:" + newSha1,
		},
		{
			"after a character of several bytes", yamlFile,
			"é: \"v1@sha1:" + sha1Hex + "\" # pin: " + git + "\n",
			1, v2, newSha1, "v1@sha1:" + sha1Hex, "v2@sha1:" + newSha1,
		},
		{
			"a value of another type", yamlFile, "a: 1 # pin: " + npm + "\n", 1, v2, "", "1", v2,
		},
		{
			"a value of a type it names", yamlFile, "a: !!str 1 # pin: " + npm + "\n",
			1, "2", "", "str 1", "str 2",
		},
		{
			"an image's name", yamlFile,
			"image: ghcr.io/o/x:1.2@sha256:" + sha256Hex + " # pin: " + image + "\n",
			1, "1.3", newSha256, "1.2@sha256:" + sha256Hex, "1.3@sha256:" + newSha256,
		},
		{
			"an escaped purl", yamlFile, "x: v1@sha256:" + sha256Hex + " # pin: " + escaped + "\n",
			1, v2, newSha256, "v1@sha256:" + sha256Hex, "v2@sha256:" + newSha256,
		},
		{
			"an Action's commit", yamlFile, "- uses: o/r/sub@" + sha1Hex + " # pin: " + git + "\n",
			1, newSha1, newSha1, "@" + sha1Hex, "@" + newSha1,
		},
		{
			"a second document", yamlFile, "a: v1\n---\nb: v1 # pin: " + npm + "\n",
			3, v2, "", "b: v1", "b: v2",
		},
		{
			"a Go string", goFile, "package a\n\nconst é = \"v1@sha1:" + sha1Hex + "\" // pin: " + git +
				"\nconst b = \"v1\"\n",
			3, v2, newSha1, "v1@sha1:" + sha1Hex, "v2@sha1:" + newSha1,
		},
		{
			"a raw Go string", goFile, "package a\nvar a = T{É: `v1`} // pin: " + npm + "\n",
			2, v2, "", "`v1`", "`v2`",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			moved := move(t, tt.file, tt.contents, tt.line, tt.version, tt.digest)

			got, err := Write(tt.file, tt.contents, []Pin{moved})
			if want := strings.Replace(tt.contents, tt.old, tt.new, 1); err != nil || got != want {
				t.Errorf("Write = %q, %v; want %q", got, err, want)
			}
		})
	}
}

// Several pins of one file move in one write.
func TestWriteSeveral(t *testing.T) {
	const contents = "a: v1 # pin: " + npm + "\nb: v1 # pin: pkg:npm/y\nc: v1 # pin: " + npm + "\n"

	got, err := Write(yamlFile, contents, []Pin{
		move(t, yamlFile, contents, 3, "v22", ""), move(t, yamlFile, contents, 1, v2, ""),
	})
	if want := "a: v2 # pin: " + npm + "\nb: v1 # pin: pkg:npm/y\nc: v22 # pin: " + npm +
		"\n"; err != nil || got != want {
		t.Errorf("Write = %q, %v; want %q", got, err, want)
	}
}

// What would not read back as the pins asked for is not written.
func TestWriteRefuses(t *testing.T) {
	const contents = "a: v1 # pin: " + npm + "\nb: v1\n"

	pin := move(t, yamlFile, contents, 1, v2, "")

	for name, change := range map[string]func(*Pin){
		"a line with no pin":   func(p *Pin) { p.Line = 2 },
		"no version":           func(p *Pin) { p.Version = "" },
		"a version of two":     func(p *Pin) { p.Version = "v2 v3" },
		"a comment's start":    func(p *Pin) { p.Version = "v2 # x" },
		"a digest of no form":  func(p *Pin) { p.Algorithm, p.Digest = sha1, "abc" },
		"another package":      func(p *Pin) { p.Purl = "pkg:npm/y" },
		"a name of its symbol": func(p *Pin) { p.Symbol = "b" },
	} {
		moved := pin
		change(&moved)

		if got, err := Write(yamlFile, contents, []Pin{moved}); err == nil {
			t.Errorf("%s: Write = %q; want an error", name, got)
		}
	}
}
