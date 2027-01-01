// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

const (
	envPins     = "m/env.yaml"
	otherFile   = "m/other.yml"
	markedGo    = "m/a.go"
	testGo      = "m/a_test.go"
	composeFile = "compose.yaml"
	digestPart  = "@sha256:3d5d3cc018e576651eeaa7e8175bce485baa96d522d17676510d3ec17b8d87b5"

	// otherPackage is what a line whose comments disagree is told.
	otherPackage = "another package"

	gitComment = " # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n"
	markedGit  = "G: 2.56.1-r4 # pin: pkg:apk/wolfi/git" + gitComment

	assetSource = "https://github.com/koalaman/shellcheck/releases/latest/download/" +
		"shellcheck-*.x86_64.tar.gz"
	assetPin    = "A: v0.12.0" + digestPart + " # pin: pkg:github/koalaman/shellcheck?file_name="
	cacheCommit = "https://github.com/actions/cache.git?ref/hash/string"
	actionPin   = "actions/cache/save@55cc8345863c7cc4c66a329aec7e433d2d1c52a9"
	assetName   = "N: shellcheck-v0.12.0.x86_64.tar.gz"

	engineImage = "registry.dagger.io/engine:v1.0.0"
	// followedTags is the setter of a project whose tags its installer image and its
	// documentation's addresses follow.
	followedTags    = "https://github.com/o/r.git"
	machineFile     = "machine.yaml"
	installerPin    = "image: ghcr.io/o/installer:v1.14.7"
	installerPurl   = "pkg:oci/installer?repository_url=ghcr.io/o/installer"
	installerSetter = " # kpt-set: ghcr.io/o/installer:${" + followedTags + "}\n"
	addressPin      = "docs: https://r.example.dev/v1.14/start/"
	addressSetter   = " # kpt-set: https://r.example.dev/v${" + followedTags +
		"?semver/major.minor}/start/\n"

	engineSetters = " # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}\n"
)

// The patterns that are searched are those of the files that marker reads, and what Read reads
// beside them, so no format is read and never searched.
func TestMarkedPatterns(t *testing.T) {
	for _, pattern := range marker.Patterns() {
		if !slices.Contains(MarkedPatterns, pattern) {
			t.Errorf("MarkedPatterns has not %s, which marker.Read reads", pattern)
		}
	}

	for _, pattern := range MarkedPatterns {
		if !slices.Contains(Patterns, pattern) && !slices.Contains(marker.Patterns(), pattern) {
			t.Errorf("MarkedPatterns has %s, which nothing reads", pattern)
		}
	}
}

// A line's marker and setter name one package, an env.yaml's pin has both, and
// a marker that cannot be read is refused in any file.
func TestWrongMarks(t *testing.T) {
	for name, tt := range map[string]struct {
		file, contents string
		// want is part of the one thing wrong, or empty when nothing is.
		want string
	}{
		"one package": {file: envPins, contents: markedGit},
		"an escaped purl": {
			file: envPins,
			contents: "P: 1.0.0 # pin: pkg:npm/%40a/b # kpt-set: " +
				"${https://www.npmjs.com/package/@a/b}\n",
		},
		"a release's file": {
			file: envPins,
			contents: assetPin + "shellcheck-*.x86_64.tar.gz # kpt-set: ${" + assetSource + "}\n" +
				assetName + " # kpt-set: ${" + assetSource + "?asset}\n",
		},
		"another file of the release": {
			file:     envPins,
			contents: assetPin + "shellcheck-*.aarch64.tar.gz # kpt-set: ${" + assetSource + "}\n",
			want:     otherPackage,
		},
		"a marked file name": {
			file: envPins,
			contents: assetName + " # pin: pkg:github/koalaman/shellcheck # kpt-set: ${" +
				assetSource + "?asset}\n",
			want: "no pin",
		},
		"another package": {
			file:     envPins,
			contents: "# why\n" + strings.Replace(markedGit, "wolfi/git", "wolfi/curl", 1),
			want:     "m/env.yaml: line 2: ",
		},
		"no marker in an env.yaml": {
			file: envPins, contents: "G: 2.56.1-r4" + gitComment,
			want: "has no marker beside it: want # pin: pkg:apk/wolfi/git",
		},
		"no marker in another file": {
			file: "m/install.yaml", contents: "G: 2.56.1-r4" + gitComment, want: "has no marker",
		},
		"no marker on an Action": {
			file:     ".github/workflows/a.yaml",
			contents: "- uses: " + actionPin + " # kpt-set: actions/cache/save@${" + cacheCommit + "}\n",
			want:     "want # pin: pkg:github/actions/cache",
		},
		"an Action": {
			file: ".github/workflows/a.yaml",
			contents: "- uses: " + actionPin + " # pin: pkg:github/actions/cache" +
				" # kpt-set: actions/cache/save@${" + cacheCommit + "}\n",
		},
		"an image by name": {
			file: composeFile,
			contents: "image: cgr.dev/o/x:latest" + digestPart +
				" # pin: pkg:oci/x?repository_url=cgr.dev/o/x # kpt-set: ${cgr.dev/o/x?name:tag@digest}\n",
		},
		"another package in another file": {
			file: "m/install.yaml", contents: strings.Replace(markedGit, "wolfi/git", "wolfi/curl", 1),
			want: otherPackage,
		},
		"a fact of a file": {file: envPins, contents: "D: v1.0.0 # kpt-set: ${dagger.toml}\n"},
		"a marked fact of a file": {
			file:     envPins,
			contents: "D: v1.0.0 # pin: pkg:github/dagger/dagger # kpt-set: ${dagger.toml}\n",
			want:     "names no package",
		},
		"an image by a file's facts": {
			file: composeFile,
			contents: "image: " + engineImage + digestPart + " # pin: pkg:oci/engine?repository_url=" +
				"registry.dagger.io/engine" + engineSetters,
		},
		"an unmarked image by a file's facts": {
			file: composeFile, contents: "image: " + engineImage + digestPart + engineSetters,
			want: "no marker beside it",
		},
		"another image by a file's facts": {
			file: composeFile,
			contents: "image: " + engineImage + digestPart + " # pin: pkg:oci/x?repository_url=" +
				"cgr.dev/x" + engineSetters,
			want: "its purl names",
		},
		"an unmarked archive by a file's facts": {
			file:     envPins,
			contents: "A: v1.0.0" + digestPart + " # kpt-set: ${dagger.toml}@${dagger.toml@linux/amd64}\n",
			want:     "no marker beside it",
		},
		"an installer image": {
			file: machineFile, contents: installerPin + " # pin: " + installerPurl + installerSetter,
		},
		"an unmarked installer image": {
			file: machineFile, contents: installerPin + installerSetter,
			want: "has no marker beside it: want # pin: " + installerPurl,
		},
		"an installer image marked as what it follows": {
			file:     machineFile,
			contents: installerPin + digestPart + " # pin: pkg:github/o/r" + installerSetter,
			want:     "does not start with a version",
		},
		"an unmarked image whose repository a file writes": {
			file: machineFile,
			contents: "image: factory.example.dev/installer/376567:v1.14.7 # kpt-set: " +
				"factory.example.dev/installer/${schematic.yaml}:${" + followedTags + "}\n",
		},
		"an unmarked image whose repository a file writes and a digest fixes": {
			file: machineFile,
			contents: "image: factory.example.dev/installer/376567:v1.14.7" + digestPart +
				" # kpt-set: factory.example.dev/installer/${schematic.yaml}:${" + followedTags + "}" +
				digestPart + "\n",
			want: "want # pin: pkg:oci/376567?repository_url=factory.example.dev/installer/376567",
		},
		"an unmarked image whose tag a file writes part of": {
			file: machineFile,
			contents: "image: ghcr.io/o/installer:v1.14.7-376567 # kpt-set: " +
				"ghcr.io/o/installer:${" + followedTags + "}-${schematic.yaml}\n",
			want: "want # pin: " + installerPurl,
		},
		"an unmarked image whose repository holds its tag": {
			file: machineFile,
			contents: "image: ghcr.io/o/v1/installer:v1 # kpt-set: ghcr.io/o/v1/installer:${" +
				followedTags + "}\n",
			want: "want # pin: pkg:oci/installer?repository_url=ghcr.io/o/v1/installer",
		},
		"an unmarked image with no registry": {
			file:     machineFile,
			contents: "image: installer:v1.14.7 # kpt-set: installer:${" + followedTags + "}\n",
			want:     "has no marker beside it",
		},
		"an address that ends as an image does": {
			file: machineFile,
			contents: "docs: https://r.example.dev/start:v1.14.7 # kpt-set: https://r.example.dev/start:${" +
				followedTags + "}\n",
		},
		"an address": {file: machineFile, contents: addressPin + addressSetter},
		"a marked address": {
			file: machineFile, contents: "docs: github.com/o/r//docs?ref=v1.14.7 # pin: pkg:github/o/r" +
				" # kpt-set: github.com/o/r//docs?ref=${" + followedTags + "}\n",
			want: "pins no package: remove pin:",
		},
		"an unmarked address a digest fixes": {
			file:     machineFile,
			contents: addressPin + digestPart + strings.TrimSuffix(addressSetter, "\n") + digestPart + "\n",
			want:     "want # pin: <purl>",
		},
		"an unreadable marker": {
			file: "m/pins.go", contents: "package m\n\nconst v = \"1.0.0\" // pin: npm/x\n",
			want: "m/pins.go: line 3: ",
		},
	} {
		got := wrongMarks(tt.file, tt.contents)

		switch {
		case tt.want == "" && len(got) > 0:
			t.Errorf("%s: wrongMarks = %q, want none", name, got)
		case tt.want != "" && (len(got) != 1 || !strings.Contains(got[0], tt.want)):
			t.Errorf("%s: wrongMarks = %q, want one that says %q", name, got, tt.want)
		}
	}
}

// Every YAML and Go file with a marker or a setter is read, but those
// .krmignore lists and Go's tests.
func TestMismarkedFiles(t *testing.T) {
	const wrong = "G: 1 # pin: git\n"

	examined, found, err := Mismarked(t.Context(), tree.Files{
		krmignore.File:       "testdata/\n",
		envPins:              markedGit + markedGit,
		otherFile:            wrong,
		"m/plain.yaml":       "a: 1\n",
		"m/testdata/in.yaml": wrong,
		markedGo:             "package m\n\nconst v = \"1\" // pin: x\n",
		testGo:               "package m\n\nconst w = \"1\" // pin: x\n",
		"m/README.md":        wrong,
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{markedGo, envPins, otherFile}; !slices.Equal(examined, want) {
		t.Errorf("examined %q, want %q", examined, want)
	}

	files := make([]string, 0, len(found))
	for _, f := range found {
		files = append(files, f.File)
	}

	if want := []string{markedGo, otherFile}; !slices.Equal(files, want) {
		t.Errorf("found something wrong in %q, want %q", files, want)
	}
}

// Each string of a pinned.go needs a marker, with or without a digest and whether or
// not another in the file has one, and a string of any other Go file does not.
func TestMismarkedPinnedGo(t *testing.T) {
	const (
		bare   = "package m\n\nconst (\n\ta = \"1.2.3\"\n\tn = 1\n)\n"
		mixed  = "package m\n\nconst (\n\ta = \"1\" // pin: pkg:apk/wolfi/git\n\tb = \"2\"\n)\n"
		marked = "package m\n\nconst a = \"1\" // pin: pkg:apk/wolfi/git\n"
	)

	examined, found, err := Mismarked(t.Context(), tree.Files{
		krmignore.File:       "testdata/\n",
		".gitattributes":     "",
		"a/" + GoFile:        bare,
		"b/" + GoFile:        mixed,
		"c/" + GoFile:        marked,
		"d/other.go":         bare,
		"testdata/" + GoFile: bare,
		"e/un" + GoFile:      bare,
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"a/" + GoFile, "b/" + GoFile, "c/" + GoFile}; !slices.Equal(examined, want) {
		t.Errorf("examined %q, want %q", examined, want)
	}

	const why = "has no marker beside it, and pinned.go holds only pins: want # pin: <purl>"

	want := []Mismark{
		{File: "a/" + GoFile, Message: `a/pinned.go: line 4: "1.2.3" ` + why},
		{File: "b/" + GoFile, Message: `b/pinned.go: line 5: "2" ` + why},
	}
	if !slices.Equal(found, want) {
		t.Errorf("found %q, want %q", found, want)
	}
}

// A value a digest fixes that has neither a marker nor a setter is found in a
// file written by hand, once, and in no other: not in one a generator writes,
// in Go's tests or in what .krmignore lists. A generated file's own marker is
// judged as any other's.
func TestMismarkedDigests(t *testing.T) {
	const (
		image      = "image: " + engineImage + digestPart
		imageInGo  = "package m\n\nconst image = \"" + engineImage + digestPart + "\"\n"
		generated  = "m/pins.gen.go"
		region     = "m/engine.yaml"
		unreadable = "m/unreadable.yaml"
	)

	files := tree.Files{
		krmignore.File: "examples/\n",
		".gitattributes": generated + " linguist-generated=true\n" +
			region + " linguist-generated\n",
		composeFile:          "a: 1\n" + image + "\n",
		envPins:              markedGit + image + engineSetters,
		markedGo:             imageInGo,
		generated:            imageInGo,
		region:               "G: 1 # pin: git\n" + image + "\n",
		testGo:               imageInGo,
		"m/examples/in.yaml": image + "\n",
		"m/pinned.yaml": image + " # pin: pkg:oci/engine" +
			"?repository_url=registry.dagger.io/engine\n",
		unreadable:              "v: 1 # pin: git\n" + image + "\n",
		"m/without-digest.yaml": "a: 1\n",
	}

	examined, found, err := Mismarked(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{composeFile, markedGo, region, envPins, "m/pinned.yaml", unreadable}
	if !slices.Equal(examined, want) {
		t.Errorf("examined %q, want %q", examined, want)
	}

	const noMarker = "no marker beside it: want # pin: <purl>"

	wants := []Mismark{
		{composeFile, composeFile + ": line 2: "},
		{markedGo, markedGo + ": line 3: "},
		{region, region + ": line 1: "},
		{envPins, envPins + ": line 2: "},
		{unreadable, unreadable + ": line 1: "},
	}
	if len(found) != len(wants) {
		t.Fatalf("found %q, want %d", found, len(wants))
	}

	for i, w := range wants {
		unmarked := !strings.HasSuffix(w.Message, "line 1: ")
		if found[i].File != w.File || !strings.HasPrefix(found[i].Message, w.Message) ||
			strings.Contains(found[i].Message, noMarker) != unmarked {
			t.Errorf("found %q, want one of %s that starts with %q", found[i], w.File, w.Message)
		}
	}

	// It is not a pin to those that read only the marked ones.
	marked, err := Marked(t.Context(), tree.Files{composeFile: image + "\n", envPins: markedGit})
	if err != nil || len(marked) != 1 {
		t.Errorf("Marked = %v, %v, want the one marked pin", marked, err)
	}
}

// Marked returns every pin with its place, and none at all when one of them has
// no marker.
func TestMarked(t *testing.T) {
	files := tree.Files{
		envPins:  markedGit,
		markedGo: "package m\n\nconst v = \"1\" // pin: pkg:npm/x\n",
	}

	got, err := Marked(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}

	places := make([]string, 0, len(got))
	for i := range got {
		places = append(places, got[i].File+" "+got[i].Symbol+" "+got[i].Purl)
	}

	want := []string{markedGo + " v pkg:npm/x", envPins + " G pkg:apk/wolfi/git"}
	if !slices.Equal(places, want) {
		t.Errorf("Marked = %q, want %q", places, want)
	}

	files[otherFile] = "G: 2.56.1-r4" + gitComment

	got, err = Marked(t.Context(), files)
	if err == nil || !strings.Contains(err.Error(), "has no marker") || got != nil {
		t.Errorf("Marked = %v, %v, want no pins and the one with no marker", got, err)
	}

	// Markers leaves that one out.
	if got, err = Markers(t.Context(), files); err != nil || len(got) != len(want) {
		t.Errorf("Markers = %v, %v, want the %d marked pins", got, err, len(want))
	}
}

// Each of Marked, Markers and MarkedAlone reads a pin that names a mirror as the public
// package's, by the update policy, and MarkedIn, by which a module installs what it pins, as
// the mirror's. A policy that cannot be read is an error.
func TestMarked_Mirrored(t *testing.T) {
	const at, public = "pkg:npm/x?repository_url=https://npm.example.com/remote", "pkg:npm/x"

	files := tree.Files{
		markedGo:    "package m\n\nconst v = \"1\" // pin: " + at + "\n",
		policy.File: "registryAliases: {npm.example.com/remote: registry.npmjs.org}\n",
	}

	readers := map[string]func(context.Context, tree.Tree) ([]marker.Pin, error){
		"Marked": Marked, "Markers": Markers, "MarkedAlone": MarkedAlone,
	}

	for name, read := range readers {
		got, err := read(t.Context(), files)
		if err != nil || len(got) != 1 || got[0].Purl != public || got[0].Written != at {
			t.Errorf("%s = %+v, %v, want %s, written as it is", name, got, err, public)
		}
	}

	in, err := MarkedIn(t.Context(), files, path.Dir(markedGo))
	if err != nil || len(in) != 1 || in[0].Purl == public {
		t.Errorf("MarkedIn = %+v, %v, want the mirror's package", in, err)
	}

	files[policy.File] = "registryAliases: 1\n"

	for name, read := range readers {
		if got, err := read(t.Context(), files); err == nil || got != nil {
			t.Errorf("%s = %+v, %v, want an error for the policy", name, got, err)
		}
	}
}

// MarkedAlone returns the pins no setter names: a Go file's, whose setter's text is
// prose, a TOML file's, and a YAML file's with a marker alone.
func TestMarkedAlone(t *testing.T) {
	alone, err := MarkedAlone(t.Context(), tree.Files{
		envPins:   markedGit + "X: 1.0.0 # pin: pkg:npm/x\n",
		markedGo:  "package m\n\nconst v = \"1\" // pin: pkg:npm/y # kpt-set: ${y}\n",
		otherFile: "G: 2.56.1-r4" + gitComment,
		"z.toml":  "[a]\nb = \"1\" # pin: pkg:npm/z\n",
	})

	places := make([]string, 0, len(alone))
	for i := range alone {
		places = append(places, alone[i].File+" "+alone[i].Symbol)
	}

	want := []string{markedGo + " v", envPins + " X", "z.toml a.b"}
	if err != nil || !slices.Equal(places, want) {
		t.Errorf("MarkedAlone = %q, %v, want %q", places, err, want)
	}

	broken := tree.Files{markedGo: "package m\n\nconst v = \"1\" // pin: x\n"}
	if alone, err = MarkedAlone(t.Context(), broken); err == nil || alone != nil {
		t.Errorf("MarkedAlone = %v, %v, want an error for a marker that cannot be read", alone, err)
	}
}
