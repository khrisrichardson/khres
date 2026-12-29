// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// markedAs returns the pin of a Go constant with value, marked with purl.
func markedAs(t *testing.T, value, purl string) *marker.Pin {
	t.Helper()

	pins, err := marker.Read("m.go", "package m\n\nconst a = \""+value+"\" // pin: "+purl+"\n")
	if err != nil || len(pins) != 1 {
		t.Fatalf("%s: %+v, %v; want one pin", purl, pins, err)
	}

	return &pins[0]
}

const (
	aVersion = "v1"
	aCommit  = "@sha1:0589c17680e5eeec00006e2f441222b0f18c7ee9"
	aDigest  = "@sha256:cf23135c4dc42f4031f6e68af92e312f2a1540c4071005d47ed82dbd58201cc3"
)

// A pin with a marker alone has the setter that Purl reads back as its marker, and the
// template of that setter writes its value whole.
func TestSetLines(t *testing.T) {
	const (
		talos   = "https://github.com/siderolabs/talos"
		archive = "https://cli.example.dev/releases/latest/tool.zip"
		image   = "localhost:5000/o/app"
		npm     = "https://www.npmjs.com/package/"
		wolfi   = "https://packages.wolfi.dev/os?name="
	)

	for purl, tt := range map[string]struct{ value, setter, template string }{
		"pkg:apk/wolfi/libstdc++":                      {"16.1.0-r0", wolfi + "libstdc++", ""},
		"pkg:cargo/taplo-cli":                          {"0.10.0", taploSetter, ""},
		"pkg:npm/prettier":                             {"3.10.3", npm + "prettier", ""},
		"pkg:npm/@o/rule":                              {"1.0.0", npm + "@o/rule", ""},
		talosSource:                                    {"v1.14.9", talos + ".git", ""},
		"pkg:oci/app?repository_url=" + image:          {aVersion + aDigest, image, ""},
		"pkg:oci/x?repository_url=ghcr.io/o/x":         {aVersion, "ghcr.io/o/x", "${ghcr.io/o/x:tag}"},
		"pkg:generic/tool.zip?download_url=" + archive: {"1.0" + aDigest, archive, ""},
		"pkg:github/siderolabs/talos?file_name=talosctl-*": {
			"v1.14.9" + aDigest, talos + "/releases/latest/download/talosctl-*", "",
		},
		"pkg:github/siderolabs/talos?file_name=talosctl-linux-amd64": {
			"v1.14.9" + aDigest, talos + "/releases/latest/download/talosctl-linux-amd64", "",
		},
		// A commit alone stands after its repository, wherever in it the pin points.
		"pkg:github/o/r": {
			"github.com/o/r/a/b" + strings.Replace(aCommit, "sha1:", "", 1),
			"https://github.com/o/r.git",
			"o/r@${https://github.com/o/r.git?ref/hash/string}",
		},
		// A subpath says what of the source is used, whose versions are the source's.
		talosSource + "#cmd/talosctl": {
			"v1.14.9" + aCommit, talos + ".git",
			"${" + talos + ".git}@sha1:${" + talos + ".git?ref/hash/string}",
		},
	} {
		if tt.template == "" {
			tt.template = "${" + tt.setter + "}"
		}

		p := markedAs(t, tt.value, purl)

		if got, err := SetterOf(p); err != nil || got != tt.setter {
			t.Errorf("SetterOf(%s) = %q, %v; want %q", purl, got, err, tt.setter)
		}

		got, err := templateOf(p)
		if err != nil || got != tt.template {
			t.Errorf("templateOf(%s) = %q, %v; want %q", purl, got, err, tt.template)

			continue
		}

		lines, err := SetLines("a", p)
		if err != nil {
			t.Errorf("SetLines(%s): %v", purl, err)
		}

		line, rest, _ := strings.Cut(lines, "\n")

		var file string
		if strings.Contains(purl, "*") {
			file = "aFile: \"talosctl-v1.14.9\" # kpt-set: ${" + tt.setter + "?asset}\n"
		}

		if rest != file {
			t.Errorf("%s: %q after its line; want %q", purl, rest, file)
		}

		if set, ok := Parse(line); !ok || !strings.HasSuffix(set[0].Value, p.Value()) ||
			set[0].Template != got {
			t.Errorf("%s: Parse(%s) = %+v; want %s to write %q", purl, line, set, got, p.Value())
		}

		if wrong := wrongMarks("a.yaml", lines); len(wrong) != 0 {
			t.Errorf("%s: %s", purl, wrong)
		}
	}
}

// A purl no setter reads back as has none, whatever is left out of it.
func TestSetterOfRefuses(t *testing.T) {
	for _, purl := range []string{
		"pkg:golang/go",
		"pkg:apk/alpine/git",
		"pkg:apk/wolfi/git?arch=x86_64",
		"pkg:oci/talos",
		"pkg:oci/other?repository_url=ghcr.io/o/x",
		"pkg:oci/x?repository_url=o/x",
		"pkg:generic/tool.zip",
		"pkg:generic/tool?download_url=https://github.com/o/tool",
		"pkg:oci/%7Bx%7D?repository_url=ghcr.io/o/%7Bx%7D",
		"pkg:github/o/r?file_name=a/b",
		"pkg:npm/tool?repository_url=https://npm.example.dev",
	} {
		got, err := SetterOf(markedAs(t, "1.0.0", purl))
		if err == nil || !strings.Contains(err.Error(), purl) {
			t.Errorf("SetterOf(%s) = %q, %v; want an error that names it", purl, got, err)
		}
	}
}

// A pin whose value holds more, or less, than its setter would write has no template: a
// lookup that wrote the rest would report a move where nothing moved.
func TestSetLinesRefuses(t *testing.T) {
	for purl, value := range map[string]string{
		"pkg:github/o/r?file_name=a.zip":                               aVersion,
		"pkg:generic/a.zip?download_url=https://cli.example.dev/a.zip": aVersion,
		"pkg:github/o/r?file_name=b.zip":                               aVersion + aCommit,
		"pkg:github/o/fixed":                                           aVersion + aDigest,
		"pkg:npm/tool":                                                 "1.0.0" + aDigest,
		"pkg:apk/wolfi/git":                                            "1.0-r0" + aCommit,
		"pkg:oci/x?repository_url=ghcr.io/o/x":                         aVersion + aCommit,
	} {
		got, err := SetLines("a", markedAs(t, value, purl))
		if err == nil || !strings.Contains(err.Error(), purl) {
			t.Errorf("SetLines(%s) = %q, %v; want an error that names it", purl, got, err)
		}
	}
}
