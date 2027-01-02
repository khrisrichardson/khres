// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	sha1Hex   = "39d5bdcf34db54e944facac5cf6e8b03db5e2b99"
	sha256Hex = "3d5d3cc018e576651eeaa7e8175bce485baa96d522d17676510d3ec17b8d87b5"

	yamlFile = "a/env.yaml"
	goFile   = "a/pins.go"

	npm = "pkg:npm/x"
	v1  = "v1"
)

// Each form in use is read with its package, its version, what fixes its
// content, and where it stands.
func TestReadForms(t *testing.T) {
	for _, tt := range []struct {
		written, purl, value       string
		version, algorithm, digest string
	}{
		{"pkg:apk/wolfi/git", "", "2.56.1-r4", "2.56.1-r4", "", ""},
		{"pkg:npm/prettier", "", "3.10.3", "3.10.3", "", ""},
		{"pkg:npm/@scope/name", "pkg:npm/%40scope/name", "1.0.0", "1.0.0", "", ""},
		{"pkg:cargo/taplo-cli", "", "0.10.0", "0.10.0", "", ""},
		{
			"pkg:github/betterleaks/betterleaks", "", "v1.10.1@sha1:" + sha1Hex,
			"v1.10.1", sha1, sha1Hex,
		},
		{
			"pkg:oci/talos?repository_url=ghcr.io/siderolabs/talos",
			"pkg:oci/talos?repository_url=ghcr.io%2Fsiderolabs%2Ftalos",
			"v1.14.8@sha256:" + sha256Hex, "v1.14.8", sha256, sha256Hex,
		},
		{
			"pkg:github/koalaman/shellcheck?file_name=shellcheck-*.linux.x86_64.tar.gz",
			"pkg:github/koalaman/shellcheck?file_name=shellcheck-%2A.linux.x86_64.tar.gz",
			"v0.12.0@sha256:" + sha256Hex, "v0.12.0", sha256, sha256Hex,
		},
		{
			"pkg:generic/cli.zip?download_url=https://example.com/latest/cli.zip",
			"pkg:generic/cli.zip?download_url=https:%2F%2Fexample.com%2Flatest%2Fcli.zip",
			"0.9.9@sha256:" + sha256Hex, "0.9.9", sha256, sha256Hex,
		},
	} {
		want := Pin{
			Line: 2, Symbol: "tool", Written: tt.written, Purl: tt.purl,
			Version: tt.version, Algorithm: tt.algorithm, Digest: tt.digest,
		}
		if want.Purl == "" {
			want.Purl = tt.written
		}

		for file, contents := range map[string]string{
			yamlFile: "# why\ntool: " + tt.value + " # pin: " + tt.written + "\n",
			goFile:   "package a\nconst tool = \"" + tt.value + "\" // pin: " + tt.written + "\n",
		} {
			want.File = file

			got, err := Read(file, contents)
			if err != nil || !slices.Equal(got, []Pin{want}) {
				t.Errorf("Read(%q) = %+v, %v; want %+v", contents, got, err, want)
			}
		}
	}
}

// An escaped and a readable purl name one package, and each stays as written.
func TestReadEscaped(t *testing.T) {
	got, err := Read(yamlFile, "a: v1 # pin: pkg:oci/x?repository_url=ghcr.io/o/x\n"+
		"b: v1 # pin: pkg:oci/x?repository_url=ghcr.io%2Fo%2Fx\n")
	if err != nil || len(got) != 2 || got[0].Purl != got[1].Purl ||
		got[0].Written == got[1].Written {
		t.Errorf("Read = %+v, %v; want one package written two ways", got, err)
	}
}

// A value is named by its place in the file, whatever comments stand beside it.
func TestReadSymbols(t *testing.T) {
	const mark = " # pin: " + npm

	for contents, want := range map[string]string{
		"a: v1" + mark + "\n":                                 "a",
		"a: v1" + mark:                                        "a",
		"a: v1" + mark + "\r\n":                               "a",
		"a: 'v1'" + mark + " # kpt-set: ${x}\n":               "a",
		"a: v1 # kpt-set: ${x}" + mark + "\n":                 "a",
		"a:\n  b:\n  - c: v1" + mark + "\n    d: v2\n":        "a.b[0].c",
		"a: v0\n---\nb: v1" + mark + "\n":                     "b",
		"a: {\n  b: v1," + mark + "\n  c: v2\n}\n":            "a.b",
		"t: |\n  # pin: " + npm + "\na: v1" + mark + "\n":     "a",
		"t: 'x # pin: " + npm + "'\na: v1" + mark + "\n":      "a",
		"t: |\n " + mark + "\n " + mark + "\na: v1" + mark:    "a",
		"# a pin: a value to keep current\na: v1" + mark + "": "a",
	} {
		got, err := Read(yamlFile, contents)
		if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Version != v1 {
			t.Errorf("Read(%q) = %+v, %v; want %s", contents, got, err, want)
		}
	}

	const goMark = " // pin: " + npm + "\n"

	for contents, want := range map[string]string{
		"const (\n\ta = `v1`" + goMark + ")\n":                                      "a",
		"var a, b = \"v0\",\n\t\"v1\"" + goMark:                                     "b",
		"var a = \"v0\",\n\t\"v1\"" + goMark:                                        "a",
		"var a = map[string]string{\n\t\"x\": \"v1\"," + goMark + "}\n":             "a.x",
		"var a = T{\n\tB: U{\n\t\tC: \"v1\"," + goMark + "\t},\n}\n":                "a.B.C",
		"func f() string {\n\treturn \"v1\"" + goMark + "}\n":                       "f",
		"// a pin: a value to keep current\nconst a = \"v1\"" + goMark:              "a",
		"type T struct {\n\tA string `json:\"a\"` // a\n}\nvar a = \"v1\"" + goMark: "a",
	} {
		got, err := Read(goFile, "package a\n"+contents)
		if err != nil || len(got) != 1 || got[0].Symbol != want || got[0].Version != v1 {
			t.Errorf("Read(%q) = %+v, %v; want %s", contents, got, err, want)
		}
	}
}

// A marker that names no package, or names its version, is refused, and so is
// a value that does not say what the marker's package is pinned to.
func TestReadRefusesMarker(t *testing.T) {
	for _, tt := range []struct{ marker, value string }{
		{"pgk:npm/x", v1},
		{"pkg:nmp/x", v1},
		{"pkg:npm", v1},
		{"npm/x", v1},
		{"", v1},
		{npm + "@1.0.0", v1},
		{npm + "?checksum=sha256:" + sha256Hex, v1},
		{"pkg:oci/x?tag=v1", v1},
		{npm + "?vers=vers:npm/>1", v1},
		{npm + " and why", v1},
		{npm, ""},
		{npm, "ghcr.io/o/x:v1@sha256:" + sha256Hex},
		{npm, "v1 or later"},
		{npm, sha1Hex},
		{npm, sha256Hex},
		{npm, strings.ToUpper(sha256Hex)},
		{npm, sha256Hex + "@sha256:" + sha256Hex},
		{npm, "@sha256:" + sha256Hex},
		{npm, "v1@sha256:" + sha1Hex},
		{npm, "v1@sha256:" + strings.ToUpper(sha256Hex)},
		{npm, "v1@md5:" + sha1Hex},
		{npm, "v1@" + sha1Hex},
	} {
		for file, contents := range map[string]string{
			yamlFile: "a: v0\nb: \"" + tt.value + "\" # pin: " + tt.marker + "\n",
			goFile:   "package a\nconst b = \"" + tt.value + "\" // pin: " + tt.marker + "\n",
		} {
			got, err := Read(file, contents)
			if err == nil || !strings.HasPrefix(err.Error(), file+": line 2: ") {
				t.Errorf("Read(%q) = %+v, %v; want it refused by file and line", contents, got, err)
			}
		}
	}
}

// An APK's value may start with the package its purl names, as apko lists it, and a move
// writes the version alone. Another package, or a word that pins no version, is refused.
func TestReadAPK(t *testing.T) {
	const (
		was, is = "2.50.0-r0", "2.50.0-r1"
		mark    = " # pin: pkg:apk/wolfi/git\n"
	)

	for _, name := range []string{"", "git="} {
		contents := "packages:\n- " + name + was + mark + "- curl\n"

		got, err := Read(yamlFile, contents)
		if err != nil || len(got) != 1 || got[0].Version != was {
			t.Fatalf("Read(%q) = %+v, %v; want %s", contents, got, err, was)
		}

		got[0].Version = is

		moved, err := Write(yamlFile, contents, got)
		if want := strings.Replace(contents, was, is, 1); err != nil || moved != want {
			t.Errorf("Write = %q, %v; want %q", moved, err, want)
		}
	}

	for _, value := range []string{
		"git", "git~2.50", "git~=2.50", "git>2.50", "git>=2.50", "git==2.50", "git=", "gitk=" + was,
	} {
		got, err := Read(yamlFile, "packages:\n- "+value+mark)
		if err == nil || !strings.HasPrefix(err.Error(), yamlFile+": line 2: ") {
			t.Errorf("Read of %s = %+v, %v; want it refused by file and line", value, got, err)
		}
	}
}

// A marker with a login in an address is refused in every kind of file by its line, and no
// message has the login, not even one about a marker that is wrong otherwise. The user of
// an SSH address is none.
func TestReadRefusesLogin(t *testing.T) {
	const hidden = "hunter2"

	const (
		repository = "pkg:generic/r?vcs_url="
		image      = "pkg:oci/r?repository_url="
	)

	for _, purl := range []string{
		repository + "git+https://user:" + hidden + "@git.example/o/r",
		repository + "git+https://" + hidden + "@git.example/o/r",
		repository + "git%2Bhttps:%2F%2Fuser%3A" + hidden + "%40git.example%2Fo%2Fr",
		repository + "git%252Bhttps%253A%252F%252Fuser%253A" + hidden + "%2540git.example%252Fo%252Fr",
		repository + "git+ssh://git:" + hidden + "@git.example/o/r",
		repository + "git+https://user:" + hidden + "@git.example/o/r and more",
		repository + "git+https%3A//user:" + hidden + "%40git.example/o/r&of=100%",
		image + "user:" + hidden + "@registry.example/o/r",
		image + "user%3A" + hidden + "%40registry.example%2Fo%2Fr",
		image + hidden + "@registry.example:5000/o/r",
		"pkg:oci/r?arch=amd64&repository_url=user:" + hidden + "@registry.example/o/r",
		repository + "git+https://user:" + hidden + "?a@git.example/o/r",
		repository + "git+https://user:" + hidden + "/a@git.example/o/r",
		repository + "git+https://user:" + hidden + "#a@git.example/o/r",
		repository + "git+https://user:" + hidden + "%2Fa@git.example/o/r",
		repository + "git+https://user:1" + hidden + "/a@git.example/o/r",
		repository + "git+ssh://git:" + hidden + "/a@git.example/o/r",
		image + "user:" + hidden + "/a@registry.example/o/r",
		image + "user:" + hidden + "?a@registry.example/o/r",
		repository + "git+https://user:12/" + hidden + "@git.example/o/r",
		repository + "git+https://user:12?" + hidden + "@git.example/o/r",
		repository + "git+https://user:/" + hidden + "@git.example/o/r",
		repository + "git+ssh://git:12/" + hidden + "@git.example:22/o/r",
		repository + "git+https://token/" + hidden + "@git.example/o/r",
		repository + "git%2Bhttps:%2F%2Fuser%3A12%2F" + hidden + "%40git.example%2Fo%2Fr",
		image + "user:12/" + hidden + "@registry.example/o/r",
	} {
		for file, contents := range map[string]string{
			yamlFile: "\nr: v1.0.0 # pin: " + purl + "\n",
			"a.toml": "\nr = \"v1.0.0\" # pin: " + purl + "\n",
			goFile:   "package a\nconst r = \"v1.0.0\" // pin: " + purl + "\n",
		} {
			_, err := Read(file, contents)
			if !errors.Is(err, errLogin) || strings.Contains(err.Error(), hidden) ||
				!strings.HasPrefix(err.Error(), file+": line 2: ") {
				t.Errorf("%s with %s: %v; want it refused by its line, without the login",
					file, purl, err)
			}
		}

		if _, err := Canonical(purl); !errors.Is(err, errLogin) {
			t.Errorf("Canonical of %s = %v; want it refused", purl, err)
		}
	}

	for _, purl := range []string{
		repository + "git+https://git.example/o/r",
		repository + "git+ssh://git@git.example/o/r",
		repository + "git+https://git.example/@o/r",
		repository + "git+https://git.example:8443/@o/r",
		repository + "git+https://[::1]:8443/@o/r",
		repository + "git+https://git:8443/@o/r",
		repository + "git+https://git/o/r@v1.2",
		image + "registry:5000/o/r&vcs_url=git+ssh://git@git.example/o/r",
		image + "registry.example:5000/o/r",
	} {
		if _, err := Canonical(purl); err != nil {
			t.Errorf("Canonical of %s: %v; want no error", purl, err)
		}
	}
}

// A marker that stands beside no value of its own is refused, never skipped,
// wherever a parser would drop its comment.
func TestReadRefusesPlace(t *testing.T) {
	const mark = "# pin: " + npm

	for _, contents := range []string{
		mark + "\n",
		mark + "\na: v1\n",
		"a: v1\n" + mark + "\n",
		"a: v1\n" + mark + "\nb: v1\n",
		"a: " + mark + "\n",
		"a: " + mark + "\n  b: v1\n",
		"a: | " + mark + "\n  v1\n",
		"a: |- " + mark + "\n  v1\n",
		"a: [v1] " + mark + "\n",
		"a: {b: v1, c: v1} " + mark + "\n",
		"a: [ " + mark + "\n  v1]\n",
		"a: { " + mark + "\n  b: v1}\n",
		"a: [v0, v1, " + mark + "\n  v2]\n",
		"a: &x v1\nb: *x " + mark + "\n",
		"a: v1\n... " + mark + "\n",
		"--- " + mark + "\na: v1\n",
		"a: v1 " + mark + " " + mark + "\n",
		"a: \"v\\\n  1\" " + mark + "\n",
		"a: [v1 # pin:\n",
	} {
		if got, err := Read(yamlFile, contents); err == nil {
			t.Errorf("Read(%q) = %+v, want it refused", contents, got)
		}
	}

	const goMark = "// pin: " + npm + "\n"

	for _, contents := range []string{
		goMark + "const a = \"v1\"\n",
		"const a = 1 " + goMark,
		"const a, b = \"v1\", \"v1\" " + goMark,
		"const a = \"v\" + \"1\" " + goMark,
		"const a = `v1\n` " + goMark,
		"import \"fmt\" " + goMark,
		"const a = \"v1\" /* pin: " + npm + " */\n",
		"/*\npin: x\n# pin: " + npm + "\n*/\nconst a = \"v1\"\n",
		"const a = \n" + goMark,
	} {
		if got, err := Read(goFile, "package a\n"+contents); err == nil {
			t.Errorf("Read(%q) = %+v, want it refused", contents, got)
		}
	}
}

// The error for a marker the parser drops names its line, and no line of a pin.
func TestReadNamesUnreadLine(t *testing.T) {
	const mark = " # pin: " + npm + "\n"

	_, err := Read(yamlFile, "a: v1"+mark+"b: ["+mark+"  v1]\nc: v1"+mark)
	if err == nil || !strings.HasPrefix(err.Error(), yamlFile+": line 2: ") {
		t.Errorf("Read = %v, want line 2 named", err)
	}
}

// Only YAML, Go, TOML and shell scripts hold pins, and a file without a marker is not parsed.
func TestReadOtherFiles(t *testing.T) {
	for file, contents := range map[string]string{
		"README.md":   "a: v1 # pin: " + npm + "\n",
		"a.yaml.tmpl": "a: v1 # pin: " + npm + "\n",
		yamlFile:      "a: {{ .Template }}\n",
		goFile:        "not Go",
	} {
		if got, err := Read(file, contents); err != nil || got != nil {
			t.Errorf("Read(%s) = %+v, %v; want none", file, got, err)
		}
	}

	if got, err := Read("a.yml", "a: v1 # pin: "+npm+"\n"); err != nil || len(got) != 1 {
		t.Errorf("Read(a.yml) = %+v, %v; want its pin", got, err)
	}
}

// A Go comment alone on its line that says something before a marker is text,
// and one that starts with the marker is a marker beside no value.
func TestReadGoProse(t *testing.T) {
	const pinned = "const v = \"1.0.0\" // pin: " + npm + "\n"

	got, err := Read(goFile, "// Package a pins:\n//\n//\t"+pinned+"package a\n\n"+pinned)
	if err != nil || len(got) != 1 || got[0].Line != 6 {
		t.Errorf("Read = %+v, %v; want the pin of line 6", got, err)
	}

	for _, alone := range []string{"// pin: " + npm, "//pin: " + npm, "\t// pin: " + npm + " // why"} {
		if pins, readErr := Read(goFile, "package a\n\n"+alone+"\n"+pinned); readErr == nil {
			t.Errorf("Read of %q = %+v; want an error", alone, pins)
		}
	}

	// Beside a value, what comes before the marker does not hide it.
	for _, before := range []string{"// why # pin: ", "// why // pin: ", "//nolint:x // pin: "} {
		got, err = Read(goFile, "package a\n\nconst v = \"1.0.0\" "+before+npm+" // more\n")
		if err != nil || len(got) != 1 || got[0].Purl != npm {
			t.Errorf("Read with %q = %+v, %v; want one pin", before, got, err)
		}
	}
}

// YAML ends a line at characters an editor does not, so a file with one is
// refused, and one whose lines end as Windows writes them is read.
func TestReadLineBreaks(t *testing.T) {
	const pinned = "a: v1 # pin: " + npm

	for _, end := range []string{"\r", "\u0085", "\u2028", "\u2029"} {
		if got, err := Read(yamlFile, end+pinned+"\n"); err == nil {
			t.Errorf("Read after %q = %+v; want an error", end, got)
		}
	}

	if got, err := Read(goFile, "package a\n\nconst v = \"1\" // pin: pkg:n\rpm/x\n"); err == nil {
		t.Errorf("Read of a purl with a carriage return = %+v; want an error", got)
	}

	got, err := Read(yamlFile, "b: 1\r\n"+pinned+"\r\n")
	if err != nil || len(got) != 1 || got[0].Line != 2 {
		t.Errorf("Read of Windows lines = %+v, %v; want the pin of line 2", got, err)
	}
}

// A value another tool reads starts with its own name, which is the purl's.
func TestReadNamed(t *testing.T) {
	const (
		image = "pkg:oci/x?repository_url=localhost:5000/o/x"
		cache = "pkg:github/actions/cache"
		tag   = "1.2"
		// slashed is a tag, which may hold a slash, and no name.
		slashed = "kustomize/v5.0.0"
	)

	for _, tt := range []struct{ value, purl, version, algorithm, digest string }{
		{"localhost:5000/o/x:" + tag + "@sha256:" + sha256Hex, image, tag, sha256, sha256Hex},
		{"localhost:5000/o/x:" + tag, image, tag, "", ""},
		{"x:" + tag, "pkg:oci/x?repository_url=x", tag, "", ""},
		{tag + "@sha256:" + sha256Hex, image, tag, sha256, sha256Hex},
		{"actions/cache@" + sha1Hex, cache, sha1Hex, sha1, sha1Hex},
		{"actions/cache/restore@" + sha1Hex, cache, sha1Hex, sha1, sha1Hex},
		{"Actions/Cache@" + sha1Hex, cache, sha1Hex, sha1, sha1Hex},
		{slashed + "@sha1:" + sha1Hex, cache, slashed, sha1, sha1Hex},
		{slashed, cache, slashed, "", ""},
	} {
		got, err := Read(yamlFile, "a: "+tt.value+" # pin: "+tt.purl+"\n")
		if err != nil || len(got) != 1 || got[0].Version != tt.version ||
			got[0].Algorithm != tt.algorithm || got[0].Digest != tt.digest {
			t.Errorf("Read of %s = %+v, %v; want %+v", tt.value, got, err, tt)
		}
	}
}

// A name that is not the purl's is refused, and so is an Action at anything but
// a full commit.
func TestReadRefusesNamed(t *testing.T) {
	const (
		image  = "pkg:oci/x?repository_url=ghcr.io/o/x"
		cache  = "pkg:github/actions/cache"
		digest = "@sha256:" + sha256Hex
	)

	for _, tt := range []struct{ value, purl string }{
		{"ghcr.io/o/y:1.2" + digest, image},
		{"ghcr.io/o/x-y:1.2" + digest, image},
		{"ghcr.io/o/x/y:1.2" + digest, image},
		{"ghcr.io/o/x" + digest, image},
		{"ghcr.io/o/x:" + digest, image},
		{"ghcr.io:1/o/x" + digest, "pkg:oci/x?repository_url=ghcr.io"},
		{"ghcr.io/o/x:1.2" + digest, "pkg:oci/x"},
		{":1.2" + digest, "pkg:oci/x"},
		{"actions/checkout@" + sha1Hex, cache},
		{"actions/cache-x@" + sha1Hex, cache},
		{"actions/cache-x/save@" + sha1Hex, cache},
		{"cache@" + sha1Hex, cache},
		{"actions/cache@" + sha1Hex[:12], cache},
		{"actions/cache@v4", cache},
		{"actions/cache@", cache},
		{"actions/cache", cache},
		{"actions/cache/save", cache},
		{"actions/cache@sha1:" + sha1Hex, cache},
	} {
		if got, err := Read(yamlFile, "a: "+tt.value+" # pin: "+tt.purl+"\n"); err == nil {
			t.Errorf("Read of %s beside %s = %+v; want an error", tt.value, tt.purl, got)
		}
	}
}

// What a value is refused for says what to write in its place.
func TestReadSaysWhatToWrite(t *testing.T) {
	const (
		nginx  = "pkg:oci/nginx?repository_url=docker.io/library/nginx"
		digest = "@sha256:" + sha256Hex
	)

	for _, tt := range []struct{ value, purl, want string }{
		{"nginx:1.27.3", nginx, "write docker.io/library/nginx:1.27.3, or"},
		{"nginx:1.27.3" + digest, nginx, "write docker.io/library/nginx:1.27.3" + digest + ", or"},
		{"localhost:5000/nginx", nginx, "write docker.io/library/nginx:<tag>, or"},
		{"docker.io/library/nginx" + digest, nginx, "write docker.io/library/nginx:<tag>" + digest},
		{"nginx:1.27.3", "pkg:oci/nginx", "give the purl repository_url"},
		{"actions/checkout@v4", "pkg:github/actions/checkout", "write actions/checkout@ and the 40"},
		{"actions/cache/save", "pkg:github/actions/cache", "write actions/cache/save@ and the 40"},
	} {
		_, err := Read(yamlFile, "a: "+tt.value+" # pin: "+tt.purl+"\n")
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Read of %s beside %s = %v; want it to say %q", tt.value, tt.purl, err, tt.want)
		}
	}
}

// bareRepository is the purl of a repository, and of none of its files.
const bareRepository = "pkg:github/o/x"

// An image is a tag and a digest beside a purl that names its repository.
func TestImage(t *testing.T) {
	const (
		nameless = "pkg:oci/x"
		image    = nameless + "?repository_url=localhost:5000/o/x"
		digest   = "@sha256:" + sha256Hex
	)

	for _, tt := range []struct{ value, purl, want string }{
		{"localhost:5000/o/x:1.2" + digest, image, "localhost:5000/o/x"},
		{"latest" + digest, image, "localhost:5000/o/x"},
		{"1.2", image, ""},
		{"1.2" + digest, nameless, ""},
		{"1.2" + digest, bareRepository + "?file_name=x&repository_url=ghcr.io/o/x", ""},
		{"1.2@sha1:" + sha1Hex, bareRepository, ""},
	} {
		pins, err := Read(yamlFile, "a: "+tt.value+" # pin: "+tt.purl+"\n")
		if err != nil || len(pins) != 1 {
			t.Fatalf("Read of %s = %+v, %v; want a pin", tt.value, pins, err)
		}

		if got, ok := pins[0].Image(); got != tt.want || ok != (tt.want != "") {
			t.Errorf("Image of %s beside %s = %q, %v; want %q", tt.value, tt.purl, got, ok, tt.want)
		}
	}
}

// A release's file is a tag and a digest beside a purl that names it, by its real
// name even where the marker has a pattern, and no other pin is one.
func TestReleaseFile(t *testing.T) {
	const pattern, digest = bareRepository + "?file_name=x-*.zip", "@sha256:" + sha256Hex

	for _, tt := range []struct{ value, purl, file, named string }{
		{"v1.2" + digest, pattern, "x-v1.2.zip", bareRepository + "?file_name=x-v1.2.zip"},
		{
			"v1.2" + digest, bareRepository + "?file_name=x_v*.zip", "x_v1.2.zip",
			bareRepository + "?file_name=x_v1.2.zip",
		},
		{
			"v1.2" + digest, bareRepository + "?file_name=x.zip", "x.zip",
			bareRepository + "?file_name=x.zip",
		},
		{"v1.2", pattern, "", bareRepository + "?file_name=x-v1.2.zip"},
		{"v1.2" + digest, bareRepository, "", bareRepository},
		{"v1.2" + digest, "pkg:generic/x?file_name=x.zip", "", "pkg:generic/x?file_name=x.zip"},
	} {
		pins, err := Read(yamlFile, "a: "+tt.value+" # pin: "+tt.purl+"\n")
		if err != nil || len(pins) != 1 {
			t.Fatalf("Read of %s = %+v, %v; want a pin", tt.value, pins, err)
		}

		repository, name, ok := pins[0].ReleaseFile()
		if ok != (tt.file != "") || ok && (repository != "o/x" || name != tt.file) {
			t.Errorf("ReleaseFile of %s beside %s = %q, %q, %v; want %q", tt.value, tt.purl,
				repository, name, ok, tt.file)
		}

		if got := pins[0].Named(); got != tt.named {
			t.Errorf("Named of %s beside %s = %q; want %q", tt.value, tt.purl, got, tt.named)
		}
	}
}

func TestArchive(t *testing.T) {
	const address = "https://example.com/latest/cli.zip"

	for _, tt := range []struct{ value, purl, address string }{
		{"1.2@sha256:" + sha256Hex, "pkg:generic/cli.zip?download_url=" + address, address},
		{"1.2", "pkg:generic/cli.zip?download_url=" + address, ""},
		{"1.2@sha256:" + sha256Hex, "pkg:generic/cli.zip", ""},
		{"1.2@sha256:" + sha256Hex, "pkg:oci/cli?download_url=" + address, ""},
	} {
		pins, err := Read(yamlFile, "a: "+tt.value+" # pin: "+tt.purl+"\n")
		if err != nil || len(pins) != 1 {
			t.Fatalf("Read of %s = %+v, %v; want a pin", tt.value, pins, err)
		}

		if got, ok := pins[0].Archive(); got != tt.address || ok != (tt.address != "") {
			t.Errorf("Archive of %s beside %s = %q, %v; want %q", tt.value, tt.purl, got, ok, tt.address)
		}
	}
}

// Of names a pin's package within one type and namespace of purl, unescaped.
func TestOf(t *testing.T) {
	for purl, want := range map[string]string{
		"pkg:apk/wolfi/libstdc%2B%2B": "libstdc++",
		"pkg:apk/alpine/git":          "",
		"pkg:cargo/wolfi":             "",
		"pkg:golang/wolfi/x":          "",
	} {
		p := &Pin{Purl: purl, Version: v1}
		if got, ok := p.Of("apk", "wolfi"); got != want || ok != (want != "") {
			t.Errorf("Of of %s = %q, %v; want %q", purl, got, ok, want)
		}
	}

	if got, ok := (&Pin{Purl: "pkg:cargo/taplo-cli"}).Of("cargo", ""); got != "taplo-cli" || !ok {
		t.Errorf("Of of a crate = %q, %v", got, ok)
	}
}

// An image has a repository without a digest too, and a file that no sha256
// fixes is mutable, wherever it is from.
func TestUnfixed(t *testing.T) {
	const image, file = "pkg:oci/x?repository_url=ghcr.io/o/x", bareRepository + "?file_name=x.zip"

	for _, tt := range []struct {
		purl, algorithm, repository string
		mutable                     bool
	}{
		{image, "", "ghcr.io/o/x", false},
		{image, sha256, "ghcr.io/o/x", false},
		{file, "", "", true},
		{file, sha1, "", true},
		{file, sha256, "", false},
		{"pkg:generic/x?download_url=https://example.com/x", "", "", true},
		{bareRepository, "", "", false},
	} {
		p := &Pin{Purl: tt.purl, Version: v1, Algorithm: tt.algorithm}
		if got, ok := p.Repository(); got != tt.repository || ok != (tt.repository != "") {
			t.Errorf("Repository of %s = %q, %v; want %q", tt.purl, got, ok, tt.repository)
		}

		if got := p.MutableFile(); got != tt.mutable {
			t.Errorf("MutableFile of %s by %q = %v, want %v", tt.purl, tt.algorithm, got, tt.mutable)
		}
	}
}

// Npm names a pin's npm package, with its scope, and no other pin's.
func TestNpm(t *testing.T) {
	for purl, want := range map[string]string{
		npm: strings.TrimPrefix(npm, "pkg:npm/"), "pkg:npm/%40dprint/toml": "@dprint/toml",
		"pkg:apk/wolfi/git": "", "not a purl": "",
	} {
		pin := Pin{Purl: purl}
		if got, ok := pin.Npm(); got != want || ok != (want != "") {
			t.Errorf("Npm of %s = %q, %t, want %q", purl, got, ok, want)
		}
	}
}

// OtherRegistry names a registry or a download that is not of the public registry of a
// purl's type, however its address is written, and nothing of an image or a generic file.
// Of and Npm say nothing of its packages.
func TestOtherRegistry(t *testing.T) {
	const own = "https://packages.example/npm"

	for purl, want := range map[string]string{
		"pkg:npm/a": "",
		"pkg:npm/a?repository_url=https://registry.npmjs.org/":         "",
		"pkg:npm/a?repository_url=Registry.npmjs.org":                  "",
		"pkg:npm/a?repository_url=" + own:                              own,
		"pkg:npm/a?repository_url=registry.npmjs.org.example":          "registry.npmjs.org.example",
		"pkg:cargo/a?repository_url=https://index.crates.io":           "",
		"pkg:cargo/a?repository_url=" + own:                            own,
		"pkg:apk/wolfi/a?repository_url=https://packages.wolfi.dev/os": "",
		"pkg:apk/wolfi/a?repository_url=" + own:                        own,
		"pkg:apk/alpine/a?repository_url=https://packages.wolfi.dev":   "https://packages.wolfi.dev",
		"pkg:github/o/a?repository_url=" + own:                         own,
		"pkg:oci/a?repository_url=packages.example/a":                  "",
		"no purl": "",
		"pkg:npm/a?repository_url=https%3A%2F%2Fpackages.example%2Fnpm": own,
		"pkg:npm/a?repository_url=https%3A%2F%2Fregistry.npmjs.org":     "",
		"pkg:golang/example.com/a?repository_url=" + own:                own,

		"pkg:npm/a?download_url=https://registry.npmjs.org/a/-/a-1.tgz":   "",
		"pkg:npm/a?download_url=" + own:                                   own,
		"pkg:npm/a?repository_url=registry.npmjs.org&download_url=" + own: own,
		"pkg:cargo/a?download_url=https://static.crates.io/crates/a":      "",
		"pkg:cargo/a?download_url=" + own:                                 own,
		"pkg:apk/wolfi/a?download_url=" + own:                             own,
		"pkg:generic/a?download_url=" + own:                               "",
		"pkg:npm/a?vcs_url=git%2Bhttps://git.example/a":                   "",
	} {
		if got, ok := OtherRegistry(purl); ok != (want != "") || ok && got != want {
			t.Errorf("OtherRegistry of %s = %q, %t; want %q", purl, got, ok, want)
		}
	}

	if name, ok := (&Pin{Purl: "pkg:npm/a?repository_url=" + own}).Npm(); ok {
		t.Errorf("Npm of another registry's package = %q", name)
	}

	if name, ok := (&Pin{Purl: "pkg:cargo/a?repository_url=" + own}).Of("cargo", ""); ok {
		t.Errorf("Of of another registry's crate = %q", name)
	}
}

// NpmRegistry names the registry of an npm package, with a scheme, and nothing of a file from
// elsewhere or of any other package.
func TestPin_NpmRegistry(t *testing.T) {
	const npms, file = "https://registry.npmjs.org", "download_url=https://npm.example/a"

	for purl, want := range map[string]string{
		"pkg:npm/%40o/a": npms,
		"pkg:npm/a?repository_url=registry.npmjs.org/":           npms,
		"pkg:npm/a?repository_url=https://npm.example/team":      "https://npm.example/team",
		"pkg:npm/a?repository_url=http%3A%2F%2Fnpm.example:4873": "http://npm.example:4873",
		"pkg:npm/a?repository_url=npm.example/team":              "https://npm.example/team",
		"pkg:npm/a?" + file: "",
		"pkg:npm/a?" + file + "&repository_url=npm.example":         "",
		"pkg:npm/a?" + file + "&repository_url=https://npm.example": "",
		"pkg:cargo/a?repository_url=https://npm.example":            "",
		"no purl": "",
	} {
		got, ok := (&Pin{Purl: purl}).NpmRegistry()
		if got != want || ok != (want != "") {
			t.Errorf("NpmRegistry of %s = %q, %t; want %q", purl, got, ok, want)
		}
	}
}

func TestPin_CommitAlone(t *testing.T) {
	const (
		action = "pkg:github/actions/checkout"
		commit = "3d3c42e5aac5ba805825da76410c181273ba90b1"
	)

	for name, c := range map[string]struct {
		pin  Pin
		want string
	}{
		"a commit": {
			Pin{Purl: action, Version: commit, Digest: commit},
			"https://github.com/actions/checkout",
		},
		"a commit, with GitHub written out": {
			Pin{Purl: action + "?repository_url=https://github.com", Version: commit, Digest: commit},
			"https://github.com/actions/checkout",
		},
		"a commit of another registry": {
			Pin{Purl: action + "?repository_url=https://git.example", Version: commit, Digest: commit}, "",
		},
		"a version beside it": {
			Pin{Purl: action, Version: "v7.0.0", Digest: commit}, "",
		},
		"no digest":    {Pin{Purl: action, Version: "v7.0.0"}, ""},
		"no GitHub":    {Pin{Purl: "pkg:oci/image", Version: commit, Digest: commit}, ""},
		"not a purl":   {Pin{Purl: "checkout", Version: commit, Digest: commit}, ""},
		"nothing said": {Pin{Purl: action}, ""},
	} {
		if got, ok := c.pin.CommitAlone(); got != c.want || ok != (c.want != "") {
			t.Errorf("%s: CommitAlone = %q, %t; want %q", name, got, ok, c.want)
		}
	}
}

// A pin of a Git repository has its address on any host that answers by https, and a pin
// of something else has none.
func TestPin_GitRepository(t *testing.T) {
	const (
		address  = "https://git.example/o/r"
		download = "download_url=https://git.example/r"
	)

	for purl, want := range map[string]string{
		"pkg:github/o/r":      "https://github.com/o/r",
		"pkg:github/o/r#part": "https://github.com/o/r",
		"pkg:bitbucket/o/r":   "https://bitbucket.org/o/r",
		"pkg:generic/r?vcs_url=git+https://git.example/o/r":     "https://git.example/o/r",
		"pkg:generic/r?vcs_url=git%2Bhttps://git.example/r":     "https://git.example/r",
		"pkg:github/o/r?file_name=r.zip":                        "",
		"pkg:generic/r?vcs_url=git+ssh://git@git.example/o/r":   "",
		"pkg:generic/r?vcs_url=git+http://git.example/o/r":      "",
		"pkg:generic/r?vcs_url=" + address:                      "",
		"pkg:generic/r?" + download:                             "",
		"pkg:generic/r?" + download + "&vcs_url=git+" + address: "",
		"pkg:generic/r": "",
		"pkg:npm/r":     "",
		"r":             "",
	} {
		canonical, err := Canonical(purl)
		if err != nil {
			canonical = purl
		}

		p := Pin{Purl: canonical}
		if got, ok := p.GitRepository(); ok != (want != "") || ok && got != want {
			t.Errorf("%s: GitRepository = %q, %t; want %q", purl, got, ok, want)
		}
	}
}
