// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"chainguard.dev/apko/pkg/build/types"
	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked/lockedtest"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/install"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	wolfi "github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/install"
)

// The module the tests' Go is of, and a package it pins that is not Go.
const (
	goModule = "modules/example/go"
	other    = "git"
)

// goWorkspace returns a workspace whose module pins the Wolfi packages named
// pins, and locks those named held, each a Go that holds its name.
func goWorkspace(t *testing.T, pins, held []string) tree.Files {
	t.Helper()

	contents := make(map[string]string, len(held))
	for _, name := range held {
		contents[name] = name
	}

	return goWorkspaceOf(t, pins, contents)
}

// goWorkspaceOf returns what goWorkspace does, with held giving, by its name, the
// go command of each package the module locks.
func goWorkspaceOf(t *testing.T, pins []string, held map[string]string) tree.Files {
	t.Helper()

	const release = "1.27.5-r0"

	var env strings.Builder

	for _, name := range pins {
		env.WriteString("P_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(name)) +
			": " + release + " # pin: pkg:apk/wolfi/" + name +
			" # kpt-set: ${https://packages.wolfi.dev/os?name=" + name + "}\n")
	}

	names := slices.Sorted(maps.Keys(held))

	packages := make([]lock.LockPkg, len(names))
	for i, name := range names {
		p := lockedtest.Holding(t,
			lockedtest.Entry{Name: "usr/bin/go", Link: "/usr/lib/go/bin/go"},
			lockedtest.Entry{Name: "usr/lib/go"},
			lockedtest.Entry{Name: "usr/lib/go/bin"},
			lockedtest.Entry{Name: "usr/lib/go/bin/go", Contents: []byte(held[name])})
		packages[i] = lock.LockPkg{
			Name: name, Version: release, Checksum: p.Checksum(),
			Architecture: types.ParseArchitecture(runtime.GOARCH).ToAPK(),
		}
		lockedtest.Serve(t, slices.Concat(p.Control, p.Data), &packages[i])
	}

	return tree.Files{
		goModule + "/env.yaml":          env.String(),
		goModule + "/" + wolfi.LockFile: lockedtest.Lock(t, packages...),
	}
}

// TestLockedGo checks that the Go is the one the module locks, unpacked once,
// that its key is its package's, and that closing it leaves nothing.
func TestLockedGo(t *testing.T) {
	const name = "go-1.27"

	files := goWorkspace(t, []string{other, name}, []string{other, name})

	held, err := install.LockedGo(t.Context(), files, nil, goModule)
	if err != nil {
		t.Fatal(err)
	}

	toolchain := held.Toolchain()
	if !strings.HasPrefix(toolchain.Key, "Q1") {
		t.Errorf("the key is %q, want the checksum of the package", toolchain.Key)
	}

	at, err := toolchain.Go(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Clean(at))
	if err != nil || string(got) != name {
		t.Errorf("the go command holds %q, %v; want %q", got, err, name)
	}

	if again, err := toolchain.Go(t.Context()); err != nil || again != at {
		t.Errorf("a second build gets %s, %v; want %s", again, err, at)
	}

	for range 2 {
		if err := held.Close(); err != nil {
			t.Error(err)
		}
	}

	if _, err := os.Stat(filepath.Dir(filepath.Dir(at))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("closing it leaves %s: %v", at, err)
	}
}

// TestLockedGoRefuses checks that a module that pins no Go, or two, or does not
// lock the one it pins, gives none.
func TestLockedGoRefuses(t *testing.T) {
	for want, w := range map[string]struct{ pins, held []string }{
		"of which 0": {[]string{other, "gopls"}, []string{other}},
		"of which 2": {[]string{"go-1.26", "go-1.27"}, []string{"go-1.27"}},
		"no package": {[]string{goTool}, []string{other}},
	} {
		_, err := install.LockedGo(t.Context(), goWorkspace(t, w.pins, w.held), nil, goModule)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want an error that says %q", err, want)
		}
	}
}
