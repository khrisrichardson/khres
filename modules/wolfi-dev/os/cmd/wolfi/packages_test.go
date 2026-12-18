// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"maps"
	"slices"
	"testing"

	pkglock "chainguard.dev/apko/pkg/lock"
)

// A lock of packages keeps the build base's version of each package the build
// base holds, over the version its own last lock held, so the packages
// install on the build base without moving any it holds; of the rest it keeps
// its own.
func TestHeldVersions(t *testing.T) {
	layer := testLock([]string{pin(glibcName, glibcPinned)})
	layer.Contents.Packages = []pkglock.LockPkg{
		{Name: glibcName, Version: glibcPinned, Architecture: testArch},
		{Name: libName, Version: libOld, Architecture: testArch},
	}

	previous := &pkglock.Lock{Contents: pkglock.LockContents{Packages: []pkglock.LockPkg{
		{Name: libName, Version: libNew, Architecture: testArch},
		{Name: toolName, Version: toolOld, Architecture: testArch},
	}}}

	want := map[string]string{glibcName: glibcPinned, libName: libOld, toolName: toolOld}
	if got := heldVersions(previous, layer, testArch); !maps.Equal(got, want) {
		t.Errorf("heldVersions = %v, want %v", got, want)
	}

	// Resolved with those versions held, the closure of a newer tool keeps the
	// build base's lib, though the index has a newer one.
	got, err := resolve(t.Context(), testResolver(t), []string{pin(toolName, toolNew)},
		heldVersions(previous, layer, testArch))
	if err != nil {
		t.Fatal(err)
	}

	resolved := names(got)
	if !slices.Contains(resolved, pin(libName, libOld)) {
		t.Errorf("resolve = %v, want the build base's %s", resolved, pin(libName, libOld))
	}

	layerPins := []string{pin(glibcName, glibcPinned), pin(libName, libOld)}
	if moved := moves(layerPins, resolved); len(moved) > 0 {
		t.Errorf("the resolved packages move %v of the build base", moved)
	}
}

// moves names each package an install would move from the build base's
// version, and none it holds at the same version or does not hold.
func TestMoves(t *testing.T) {
	layer := []string{pin(glibcName, glibcPinned), pin(libName, libOld)}

	installed := []string{pin(glibcName, glibcPinned), pin(libName, libNew), pin(toolName, toolNew)}

	got := moves(layer, installed)
	if want := []string{pin(libName, libNew)}; !slices.Equal(got, want) {
		t.Errorf("moves = %v, want %v", got, want)
	}

	if got := moves(layer, []string{pin(libName, libOld), pin(toolName, toolOld)}); len(got) > 0 {
		t.Errorf("moves of packages the build base holds as they are = %v, want none", got)
	}
}

// A module's lock of its packages is stale once wolfi-base's pin, the build
// base's lock or the packages move, and only then.
func TestPackagesChecksum(t *testing.T) {
	named := []string{pin(toolName, toolOld)}
	layer := testLock([]string{pin(glibcName, glibcPinned)})
	checksum := packagesChecksum(testBase, layer, named)

	lock := testLock(named)
	lock.Config.DeepChecksum = checksum

	if _, err := locked(lock, testArch, checksum, named, errStalePackageLock); err != nil {
		t.Errorf("a lock for the pins as they are: %v", err)
	}

	movedLayer := testLock([]string{pin(glibcName, "2.44-r2")})

	for _, c := range []struct {
		name     string
		checksum string
	}{
		{"a moved wolfi-base", packagesChecksum("latest@sha256:1", layer, named)},
		{"a moved build base", packagesChecksum(testBase, movedLayer, named)},
		{"a build base with no lock", packagesChecksum(testBase, &pkglock.Lock{}, named)},
		{"a moved package", packagesChecksum(testBase, layer, []string{pin(toolName, toolNew)})},
	} {
		if c.checksum == checksum {
			t.Errorf("%s keeps the checksum", c.name)
		}

		_, err := locked(lock, testArch, c.checksum, named, errStalePackageLock)
		if !errors.Is(err, errStalePackageLock) {
			t.Errorf("%s: locked = %v, want %v", c.name, err, errStalePackageLock)
		}
	}
}

// A module installs what its lock holds; with a stale lock, or one that
// would move a package of the build base, its packages as named, so the
// module still builds and its generator can rewrite the lock; any other error
// fails.
func TestChoose(t *testing.T) {
	packages := []string{pin(toolName, toolNew)}
	locked := []string{pin(glibcName, glibcPinned), pin(libName, libNew), pin(toolName, toolNew)}
	layer := []string{pin(glibcName, glibcPinned), pin(libName, libOld)}

	if got, err := choose(locked, nil, packages, nil); err != nil || !slices.Equal(got, locked) {
		t.Errorf("a current lock: choose = %v, %v, want %v", got, err, locked)
	}

	got, err := choose(nil, errStalePackageLock, packages, nil)
	if err != nil || !slices.Equal(got, packages) {
		t.Errorf("a stale lock: choose = %v, %v, want %v unlocked", got, err, packages)
	}

	if got, err := choose(locked, nil, packages, layer); err != nil || !slices.Equal(got, packages) {
		t.Errorf("a lock that moves the build base: choose = %v, %v, want %v unlocked",
			got, err, packages)
	}

	other := errors.New("read apk.lock.json: no such file")
	if _, err := choose(nil, other, packages, nil); !errors.Is(err, other) {
		t.Errorf("another error: choose = %v, want %v", err, other)
	}
}
