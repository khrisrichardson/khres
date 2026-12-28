// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"go/parser"
	"go/token"
	"path"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// The Talos release pinsEnv pins, and pins of its source and of a Wolfi package.
const (
	talosCommit = "e3d06c54ff647f9d532478881b710e6d02f25853"
	talosRef    = "v1.14.8"
	sourcePin   = "GITHUB_COM_SIDEROLABS_TALOS_GIT: " + talosRef + "@sha1:" + talosCommit +
		" # pin: pkg:github/siderolabs/talos" +
		" # kpt-set: ${https://github.com/siderolabs/talos.git}@sha1:" +
		"${https://github.com/siderolabs/talos.git?ref/hash/string}"
	gitPin = "GIT: 2.52.0-r0 # pin: pkg:apk/wolfi/git" +
		" # kpt-set: ${https://packages.wolfi.dev/os?name=git}"
)

// assetDigest is the SHA-256 digest a release asset of pinsEnv is pinned by.
const assetDigest = "sha256:" +
	"2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae"

// pinsEnv is the env.yaml pinsCode is tested with: a source pin, a release
// asset pinned by digest, its ?asset name, a digest too short to be one, and
// a Wolfi package.
const pinsEnv = sourcePin + "\n" +
	"TALOSCTL: " + talosRef + "@" + assetDigest + " # kpt-set: ${" + talosAsset + "}\n" +
	"ASSET: talosctl-linux-amd64 # kpt-set: ${" + talosAsset + "?asset}\n" +
	"SHORT: " + talosRef + "@sha256:aa # kpt-set: ${https://example.com/short}\n" +
	"# A comment, which names no setter.\n" + gitPin + "\n"

// talosAsset is the setter of the release asset pinsEnv pins.
const talosAsset = "https://github.com/siderolabs/talos/releases/latest/download/" +
	"talosctl-linux-amd64"

// pinsFileName is where pinsCode is told pinsEnv lies.
const pinsFileName = "modules/siderolabs/talos/cmd/talosctl/env.yaml"

// pins.gen.go holds what each setter of env.yaml writes, the tag and digest or
// commit of each that pins one, and the Wolfi packages, as Go that parses.
func TestPinsCode(t *testing.T) {
	code, err := pinsCode(pinsFileName, []byte(pinsEnv))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), File, code, 0); err != nil {
		t.Fatalf("pins.gen.go does not parse: %v\n%s", err, code)
	}

	// gofmt aligns a map's values, so the words are compared, not the spaces.
	words := strings.Join(strings.Fields(code), " ")
	for _, want := range []string{
		"from " + pinsFileName + ". DO NOT EDIT.",
		`"https://github.com/siderolabs/talos.git": "` + talosRef + `",`,
		`"https://github.com/siderolabs/talos.git?ref/hash/string": "` + talosCommit + `",`,
		`"` + talosAsset + `?asset": "talosctl-linux-amd64",`,
		`"https://packages.wolfi.dev/os?name=git": "2.52.0-r0",`,
		`"` + talosAsset + `": {tag: "` + talosRef + `", digest: "` + assetDigest + `"},`,
		`"https://github.com/siderolabs/talos.git": {tag: "` + talosRef +
			`", commit: "` + talosCommit + `"},`,
		`"git=2.52.0-r0",`,
		"func pinned(", "func pinnedDigest(", "func pinnedCommit(",
	} {
		if !strings.Contains(words, want) {
			t.Errorf("pins.gen.go lacks %q:\n%s", want, code)
		}
	}

	// Neither the ?asset name nor a digest too short is tag@<algorithm>:<hex>,
	// so neither pins a digest.
	for _, setter := range []string{talosAsset + "?asset", "https://example.com/short"} {
		if strings.Contains(words, `"`+setter+`": {`) {
			t.Errorf("pins.gen.go gives ${%s} a digest:\n%s", setter, code)
		}
	}
}

// pins.gen.go of an env.yaml with no digest, no Git pin and no Wolfi package
// declares no function to read them, so code that reads one does not compile.
func TestPinsCodeOnlyWhatIsPinned(t *testing.T) {
	env := "NEXT: v1.15.0 # kpt-set: ${https://example.com/next}\n"

	code, err := pinsCode(pinsFileName, []byte(env))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(strings.Join(strings.Fields(code), " "),
		`"https://example.com/next": "v1.15.0",`) {
		t.Errorf("pins.gen.go lacks the pin:\n%s", code)
	}

	for _, unwanted := range []string{"pinnedDigest", "pinnedCommit", `"=`} {
		if strings.Contains(code, unwanted) {
			t.Errorf("pins.gen.go holds %q:\n%s", unwanted, code)
		}
	}
}

// A setter that writes two values, or a pin that cannot be read, fails.
func TestPinsCodeFails(t *testing.T) {
	for name, env := range map[string]string{
		"two values": "A: v1 # kpt-set: ${https://example.com/a}\n" +
			"B: v2 # kpt-set: ${https://example.com/a}\n",
		"a Wolfi package twice": gitPin + "\n" +
			"OTHER: 2.53.0-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n",
	} {
		if _, err := pinsCode(pinsFileName, []byte(env)); err == nil {
			t.Errorf("%s: pinsCode succeeded", name)
		}
	}
}

// talosctl is the manifest of the module these tests lock.
const talosctl = `name = "talosctl"`

// pinned returns the module that pins its tools in file, which holds contents.
func pinned(t *testing.T, file, contents string) *module {
	t.Helper()

	pins, err := marker.Read(file, contents)
	if err != nil {
		t.Fatal(err)
	}

	return &module{dir: path.Dir(file), file: file, contents: contents, pins: pins}
}

// lock.gen.go gives a Dagger module that pins Wolfi packages its WolfiLock
// generator, as Go that parses, on the module's own type and clients.
func TestLockCode(t *testing.T) {
	code, err := lockCode(pinned(t, pinsFileName, pinsEnv), manifest.File, talosctl, wolfiEnv, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), LockFile, code, 0); err != nil {
		t.Fatalf("lock.gen.go does not parse: %v\n%s", err, code)
	}

	for _, want := range []string{
		"from " + pinsFileName + ". DO NOT EDIT.",
		`"dagger/talosctl/internal/dagger/clients/wolfi"`,
		"func (*Talosctl) WolfiLock(ctx context.Context, ws *dagger.Workspace)",
		"wolfi.New().PackageLock(wolfiPackages, opts)",
		"func wolfiLock() *core.File",
		`Inputs: []string{` + "\n\t\t\"" + wolfiDir + `/env.yaml",`,
		`"` + wolfiDir + `/apk.lock.json",` + "\n\t},",
		`BasePins: src.File("` + wolfiDir + `/env.yaml"),`,
		`BaseLock: src.File("` + wolfiDir + `/apk.lock.json"),`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("lock.gen.go lacks %q:\n%s", want, code)
		}
	}
}

// wolfiDir is the wolfi module's directory, which pins wolfi-base.
const wolfiDir = "modules/wolfi-dev/os/cmd/wolfi"

// A module that pins no Wolfi package gets a wolfiLock that returns no lock,
// and no generator; a manifest that names no module
// fails, as do Wolfi packages when no module pins wolfi-base.
func TestLockCodeNone(t *testing.T) {
	code, err := lockCode(
		pinned(t, pinsFileName, sourcePin+"\n"), manifest.File, talosctl, wolfiEnv, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, parseErr := parser.ParseFile(token.NewFileSet(), LockFile, code, 0); parseErr != nil {
		t.Fatalf("lock.gen.go does not parse: %v\n%s", parseErr, code)
	}

	if !strings.Contains(code, "func wolfiLock() *core.File {\n\treturn nil\n}") ||
		strings.Contains(code, "WolfiLock") {
		t.Errorf("lock.gen.go of a module with no Wolfi package:\n%s", code)
	}

	locked := pinned(t, pinsFileName, pinsEnv)
	if _, err = lockCode(locked, manifest.File, `other = 1`, wolfiEnv, false); err == nil {
		t.Error("a manifest that names no module: lockCode succeeded")
	}

	if _, err = lockCode(locked, manifest.File, talosctl, "", false); err == nil {
		t.Error("Wolfi packages with no module that pins wolfi-base: lockCode succeeded")
	}
}

// lock.gen.go of a module that pins its tools in Go names each Wolfi package's constant
// for its version, sorted by package, and the file that pins wolfi-base in Go too. A
// version that is no constant fails, since no other file could name it.
func TestLockCodeInGo(t *testing.T) {
	const file = "a/" + khrespins.GoFile

	code, err := lockCode(
		pinned(t, file, goPins), manifest.File, talosctl, wolfiDir+"/pinned.go", false)
	if err != nil {
		t.Fatal(err)
	}

	if _, parseErr := parser.ParseFile(token.NewFileSet(), LockFile, code, 0); parseErr != nil {
		t.Fatalf("lock.gen.go does not parse: %v\n%s", parseErr, code)
	}

	for _, want := range []string{
		"\t\"git=\" + gitPin,\n\t\"nodejs-26=\" + nodePin,\n}",
		"the lock of the Wolfi packages pinned.go pins",
		`BasePins: src.File("` + wolfiDir + `/pinned.go"),`,
		`BaseLock: src.File("` + wolfiDir + `/apk.lock.json"),`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("lock.gen.go lacks %q:\n%s", want, code)
		}
	}

	none := "package main\n\nconst p = \"3.10.3\" // pin: pkg:npm/prettier\n"

	code, err = lockCode(pinned(t, file, none), manifest.File, talosctl, wolfiEnv, false)
	if err != nil || !strings.Contains(code, "\nvar wolfiPackages []string\n") {
		t.Errorf("lock.gen.go with no Wolfi package lacks an empty wolfiPackages: %v\n%s", err, code)
	}

	field := "package main\n\nvar p = pins{git: \"2.52.0-r0\"} // pin: pkg:apk/wolfi/git\n"
	if code, err := lockCode(
		pinned(t, file, field), manifest.File, talosctl, wolfiEnv, false); err == nil {
		t.Errorf("lockCode of a version that is no constant = %s, want an error", code)
	}
}

// lock.gen.go of a tool module lists the release assets it pins by file name, for its
// generated code to install one by its platform; any other module's has no such list.
func TestLockCodeAssets(t *testing.T) {
	const file = "a/" + khrespins.GoFile

	source := "package main\n\nconst (\n" +
		"\tarmPin = \"v1.14.8@" + assetDigest + "\" // pin: pkg:github/a/b?file_name=b-linux-arm64\n" +
		"\tamdPin = \"v1.14.8@" + assetDigest + "\" // pin: pkg:github/a/b?file_name=b-linux-amd64\n)\n"
	want := "var releaseAssets = map[string]string{\n" +
		"\t\"b-linux-amd64\": amdPin,\n\t\"b-linux-arm64\": armPin,\n}\n"

	for _, isTool := range []bool{true, false} {
		code, err := lockCode(pinned(t, file, source), manifest.File, talosctl, wolfiEnv, isTool)
		if err != nil || strings.Contains(code, want) != isTool ||
			strings.Contains(code, "releaseAssets") != isTool {
			t.Errorf("lock.gen.go of a tool module, %t: %v\n%s", isTool, err, code)
		}
	}
}
