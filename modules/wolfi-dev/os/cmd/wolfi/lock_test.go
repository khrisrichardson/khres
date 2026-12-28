// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"chainguard.dev/apko/pkg/apk/apk"
	pkglock "chainguard.dev/apko/pkg/lock"
)

// The packages of the test index: a named package, tool, at two versions, that
// depends on a library, lib, at two versions, which depends on glibc, which the
// image pins.
const (
	testArch    = "x86_64"
	glibcName   = "glibc"
	glibcPinned = "2.44-r1"
	libName     = "lib"
	libOld      = "1.0-r0"
	libNew      = "1.1-r0"
	toolName    = "tool"
	toolOld     = "2-r0"
	toolNew     = "3-r0"
	testBase    = "latest@sha256:0"
)

// pin returns name=version, as a constraint and a lock name it.
func pin(name, version string) string {
	return name + "=" + version
}

// testResolver resolves from the test index.
func testResolver(t *testing.T) *apk.PkgResolver {
	t.Helper()

	pkg := func(name, version string, depends ...string) *apk.Package {
		return &apk.Package{Name: name, Version: version, Arch: testArch, Dependencies: depends}
	}

	repository := &apk.Repository{URI: "https://packages.example/os/" + testArch}
	index := repository.WithIndex(&apk.APKIndex{Packages: []*apk.Package{
		pkg(glibcName, glibcPinned),
		pkg(libName, libOld, glibcName),
		pkg(libName, libNew, glibcName),
		pkg(toolName, toolOld, libName),
		pkg(toolName, toolNew, libName),
	}})

	// An index read with no name is one a constraint need not name with @.
	return apk.BuildPkgResolver(t.Context(),
		[]apk.NamedIndex{apk.NewNamedRepositoryWithIndex("", index)})
}

// names returns each package of a lock as name=version.
func names(packages []pkglock.LockPkg) []string {
	out := make([]string, 0, len(packages))
	for i := range packages {
		out = append(out, pin(packages[i].Name, packages[i].Version))
	}

	return out
}

// resolve's stale check: a lock that lacks a dependency of a named package
// resolves to one that holds it, so the lock differs from what Lock writes and
// its stale check fails; a lock that matches resolves to itself.
func TestResolve(t *testing.T) {
	constraints := []string{pin(glibcName, glibcPinned), pin(toolName, toolOld)}
	want := []string{pin(glibcName, glibcPinned), pin(libName, libOld), pin(toolName, toolOld)}

	missing := map[string]string{glibcName: glibcPinned, toolName: toolOld}

	got, err := resolve(t.Context(), testResolver(t), constraints, missing)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(names(got), pin(libName, libNew)) {
		t.Errorf("a lock without lib resolves to %v, want lib at its newest, %s", names(got), libNew)
	}

	held := map[string]string{glibcName: glibcPinned, libName: libOld, toolName: toolOld}

	got, err = resolve(t.Context(), testResolver(t), constraints, held)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(names(got), want) {
		t.Errorf("a matching lock resolves to %v, want %v, as it holds it", names(got), want)
	}

	if url := "https://packages.example/os/x86_64/lib-1.0-r0.apk"; got[1].URL != url {
		t.Errorf("lib's URL = %q, want %q", got[1].URL, url)
	}
}

// A moved pin moves the package it names and keeps the versions the lock holds
// of the rest, and a package no longer needed leaves the lock.
func TestResolveMovedPin(t *testing.T) {
	held := map[string]string{
		glibcName: glibcPinned, libName: libOld, toolName: toolOld, "gone": "1-r0",
	}

	got, err := resolve(t.Context(), testResolver(t),
		[]string{pin(glibcName, glibcPinned), pin(toolName, toolNew)}, held)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{pin(glibcName, glibcPinned), pin(libName, libOld), pin(toolName, toolNew)}
	if !slices.Equal(names(got), want) {
		t.Errorf("resolve = %v, want %v", names(got), want)
	}
}

// testLock returns a lock of glibc, lib and tool for x86_64, and of tool for
// aarch64, resolved for testBase and named.
func testLock(named []string) *pkglock.Lock {
	return &pkglock.Lock{
		Config: &pkglock.Config{DeepChecksum: pinsChecksum(testBase, named)},
		Contents: pkglock.LockContents{Packages: []pkglock.LockPkg{
			{Name: toolName, Version: toolOld, Architecture: testArch},
			{Name: libName, Version: libOld, Architecture: testArch},
			{Name: glibcName, Version: glibcPinned, Architecture: testArch},
			{Name: toolName, Version: toolOld, Architecture: "aarch64"},
		}},
	}
}

// locked returns every package the lock holds for the architecture, which is
// all BuildBase installs, and fails on a lock for other pins.
func TestLocked(t *testing.T) {
	named := []string{pin(toolName, toolOld)}

	got, err := locked(testLock(named), testArch, pinsChecksum(testBase, named), named, errStaleLock)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{pin(glibcName, glibcPinned), pin(libName, libOld), pin(toolName, toolOld)}
	if !slices.Equal(got, want) {
		t.Errorf("locked = %v, want %v", got, want)
	}

	// The install names the locked packages, each at its version, and nothing
	// else.
	wantCommand := append([]string{apkBinary, "add", "--update-cache"}, want...)
	if command := addCommand(got); !slices.Equal(command, wantCommand) {
		t.Errorf("the install runs %v, want %v", command, wantCommand)
	}

	other := []string{"other=1-r0"}

	for _, c := range []struct {
		name  string
		lock  *pkglock.Lock
		arch  string
		base  string
		named []string
	}{
		{"a moved pin", testLock(named), testArch, testBase, []string{pin(toolName, toolNew)}},
		{"a moved base", testLock(named), testArch, "latest@sha256:1", named},
		{"another architecture", testLock(named), "riscv64", testBase, named},
		{"a lock without the named package", testLock(other), testArch, testBase, other},
		{"no checksum", &pkglock.Lock{}, testArch, testBase, named},
	} {
		_, err := locked(c.lock, c.arch, pinsChecksum(c.base, c.named), c.named, errStaleLock)
		if !errors.Is(err, errStaleLock) {
			t.Errorf("%s: locked = %v, want %v", c.name, err, errStaleLock)
		}
	}
}

// A stale lock of the build base installs the packages pinned.go pins, unlocked,
// a current one what it holds, and any other error fails.
func TestBaseLayer(t *testing.T) {
	named := []string{pin(toolName, toolNew)}
	layer := []string{pin(glibcName, glibcPinned), pin(toolName, toolNew)}

	if got, err := baseLayer(layer, nil, named); err != nil || !slices.Equal(got, layer) {
		t.Errorf("a current lock: baseLayer = %v, %v, want %v", got, err, layer)
	}

	stale := fmt.Errorf("apk.lock.json lacks %s: %w", named[0], errStaleLock)
	if got, err := baseLayer(nil, stale, named); err != nil || !slices.Equal(got, named) {
		t.Errorf("a stale lock: baseLayer = %v, %v, want %v unlocked", got, err, named)
	}

	other := errors.New("read apk.lock.json: no such file")
	if _, err := baseLayer(nil, other, named); !errors.Is(err, other) {
		t.Errorf("another error: baseLayer = %v, want %v", err, other)
	}
}
