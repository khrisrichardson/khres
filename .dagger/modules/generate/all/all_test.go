// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package all_test

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-git/go-git/v5"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/install"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks/host"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"

	// install and checks/host rest on packages whose tests import these, and Dagger's SDK
	// tidies this module with those tests but copies in only the packages the module imports.
	_ "github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked/lockedtest"
	_ "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/treetest"

	"dagger/generate/all"
)

// root is the root of the checkout TestCheckout runs the generators on, by
// default a small one the test makes, since under Dagger a test has only its module's
// files. To see what they would change in this repository, name it:
//
//	go test ./all -run TestCheckout -v -args -checkout "$PWD/../../.."
var root = flag.String("checkout", "", "the root of the checkout TestCheckout generates in")

// The files of the tests' checkout.
const (
	pinsFile = "a/pinned.go"
	lockFile = "a/lock.gen.go"
	bill     = "pins.json"
)

// workspace returns the root of a new checkout that pins one package, in a Go module.
func workspace(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}

	for name, contents := range map[string]string{
		"dagger.toml": "", "a/go.mod": "module dagger/a\n", "a/dagger-module.toml": "name = \"a\"\n",
		pinsFile: "package main\n\nconst cliPin = \"3.10.3\" // pin: pkg:npm/prettier\n",
	} {
		at := filepath.Join(dir, filepath.FromSlash(name))

		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(at, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// TestCheckout runs each generator on a checkout, and logs what it would change, or
// why it could not run.
func TestCheckout(t *testing.T) {
	dir, cache := *root, t.TempDir()
	if dir == "" {
		dir = workspace(t)
	} else {
		// Go keeps modules where a test can't remove them.
		kept, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}

		cache = filepath.Join(kept, "khres")
	}

	from, err := checkout.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	files, err := from.WorkingTree()
	if err != nil {
		t.Fatal(err)
	}

	runner, release := install.Runner(tree.FS{FS: files}, cache)

	defer func() {
		if err = release(); err != nil {
			t.Error(err)
		}
	}()

	changes, err := host.Generate(t.Context(), dir, runner, all.Generators()...)
	if err != nil {
		t.Fatal(err)
	}

	for i := range changes {
		t.Log(&changes[i])
	}
}

// TestGenerators checks what each generator would change on the host: those that need
// Dagger could not run, nor could Engine, Flags and Tools, where nothing names a
// release, and the others write their files.
func TestGenerators(t *testing.T) {
	want := map[string][]string{
		"generate/engine": nil, "generate/flags": nil, "generate/installs": nil,
		"generate/inventory": {bill}, "generate/pins": {lockFile}, "generate/tools": nil,
	}

	changes, err := host.Generate(t.Context(), workspace(t), nil, all.Generators()...)
	if err != nil {
		t.Fatal(err)
	}

	if len(changes) != len(want) {
		t.Errorf("got %d generators, want %d", len(changes), len(want))
	}

	for i := range changes {
		c := &changes[i]

		files, ok := want[c.Generator]
		if !ok || !slices.Equal(c.Files, files) || (c.Reason == "") != (files != nil) {
			t.Errorf("got %s, want changes to %q", c, files)
		}
	}
}
