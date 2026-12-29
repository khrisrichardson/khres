// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"go/parser"
	"go/token"
	"path"
	"strings"
	"testing"

	"dagger/generate/generated"
	"dagger/generate/generated/generatedtest"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/manifest"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// assetDigest is the SHA-256 digest the tests' release assets and image are pinned by.
const assetDigest = "sha256:" +
	"2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae"

// The files the tests' modules pin their tools in, and wolfiDir, the directory of the
// wolfi module, which pins wolfi-base.
const (
	pinsFileName = "modules/siderolabs/talos/cmd/talosctl/" + khrespins.GoFile
	wolfiDir     = "modules/wolfi-dev/os/cmd/wolfi"
	wolfiPins    = wolfiDir + "/" + khrespins.GoFile
)

// npmOnly is a pinned.go that pins no Wolfi package.
const npmOnly = "package main\n\nconst p = \"3.10.3\" // pin: pkg:npm/prettier\n"

// talosctl is the manifest of the module these tests lock.
const talosctl = `name = "talosctl"`

// pinned returns the module that pins its tools in file, which holds contents.
func pinned(t *testing.T, file, contents string) *module {
	t.Helper()

	pins, err := marker.Read(file, contents)
	if err != nil {
		t.Fatal(err)
	}

	return &module{dir: path.Dir(file), file: file, pins: pins}
}

// lock.gen.go gives a Dagger module that pins Wolfi packages its WolfiLock
// generator, as Go that parses, on the module's own type and clients.
func TestLockCode(t *testing.T) {
	code, err := lockCode(pinned(t, pinsFileName, goPins), manifest.File, talosctl, wolfiPins, false)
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
		`Inputs: []string{` + "\n\t\t\"" + wolfiDir + `/pinned.go",`,
		`"` + wolfiDir + `/apk.lock.json",` + "\n\t},",
		`BasePins: src.File("` + wolfiDir + `/pinned.go"),`,
		`BaseLock: src.File("` + wolfiDir + `/apk.lock.json"),`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("lock.gen.go lacks %q:\n%s", want, code)
		}
	}
}

// The template renders for a module that pins nothing, one that pins packages and assets,
// and the one that pins wolfi-base, and between them they render each outcome of each
// branch, so that no module is the first to.
func TestTemplate(t *testing.T) {
	counted, unrendered, err := generatedtest.Counted(templates)
	if err != nil {
		t.Fatal(err)
	}

	for _, lock := range []moduleLock{
		{},
		{Packages: []constant{{"git", "gitPin"}}, Assets: []constant{{"b-linux-arm64", "armPin"}}},
		{IsBase: true},
	} {
		lock.File, lock.Name, lock.Type = pinsFileName, "talosctl", "Talosctl"
		if _, err := generated.Go(counted, "lock.gen.go.tmpl", lock); err != nil {
			t.Error(err)
		}
	}

	for _, outcome := range unrendered() {
		t.Errorf("no case renders %s", outcome)
	}
}

// A module that pins no Wolfi package gets a wolfiLock that returns no lock,
// and no generator; a manifest that names no module
// fails, as do Wolfi packages when no module pins wolfi-base.
func TestLockCodeNone(t *testing.T) {
	code, err := lockCode(
		pinned(t, pinsFileName, npmOnly), manifest.File, talosctl, wolfiPins, false)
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

	locked := pinned(t, pinsFileName, goPins)
	if _, err = lockCode(locked, manifest.File, `other = 1`, wolfiPins, false); err == nil {
		t.Error("a manifest that names no module: lockCode succeeded")
	}

	if _, err = lockCode(locked, manifest.File, talosctl, "", false); err == nil {
		t.Error("Wolfi packages with no module that pins wolfi-base: lockCode succeeded")
	}
}

// lock.gen.go names each Wolfi package's constant for its version, sorted by package, and
// lists none for a module that pins none. A version that is no constant fails, since no
// other file could name it.
func TestLockCodePackages(t *testing.T) {
	for source, want := range map[string]string{
		goPins:  "\t\"git=\" + gitPin,\n\t\"nodejs-26=\" + nodePin,\n}",
		npmOnly: "\nvar wolfiPackages []string\n",
	} {
		code, err := lockCode(
			pinned(t, pinsFileName, source), manifest.File, talosctl, wolfiPins, false)
		if err != nil || !strings.Contains(code, want) {
			t.Errorf("lock.gen.go lacks %q: %v\n%s", want, err, code)
		}
	}

	field := "package main\n\nvar p = pins{git: \"2.52.0-r0\"} // pin: pkg:apk/wolfi/git\n"
	if code, err := lockCode(
		pinned(t, pinsFileName, field), manifest.File, talosctl, wolfiPins, false); err == nil {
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
		code, err := lockCode(pinned(t, file, source), manifest.File, talosctl, wolfiPins, isTool)
		if err != nil || strings.Contains(code, want) != isTool ||
			strings.Contains(code, "releaseAssets") != isTool {
			t.Errorf("lock.gen.go of a tool module, %t: %v\n%s", isTool, err, code)
		}
	}
}
