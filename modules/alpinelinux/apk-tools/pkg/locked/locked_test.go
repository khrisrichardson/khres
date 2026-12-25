// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package locked_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked"
	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked/lockedtest"
)

// The package the tests read, and the one file it holds.
const (
	name  = "tool"
	arch  = "x86_64"
	file  = "usr/bin/tool"
	holds = "a tool\n"
)

// open returns the package name for architecture that contents, a lock, holds.
func open(t *testing.T, contents, name, architecture string) (*locked.Package, error) {
	t.Helper()

	held, err := locked.Find(contents, name, architecture)
	if err != nil {
		return nil, err
	}

	return locked.Open(t.Context(), nil, held)
}

// serve returns a lock that names the package at a server of body by sum, and
// one for another architecture.
func serve(t *testing.T, body []byte, sum string) string {
	t.Helper()

	held := lock.LockPkg{Name: name, Architecture: arch, Checksum: sum}
	lockedtest.Serve(t, body, &held)

	return lockedtest.Lock(t, lock.LockPkg{Name: name, Architecture: "aarch64"}, held)
}

// TestOpen checks that a package's file reads as the package holds it.
func TestOpen(t *testing.T) {
	t.Parallel()

	made := lockedtest.New(t, file, []byte(holds))

	p, err := open(t, serve(t, slices.Concat(made.Control, made.Data), made.Checksum()), name, arch)
	if err != nil {
		t.Fatal(err)
	}

	got, err := fs.ReadFile(p, file)
	if err != nil || string(got) != holds {
		t.Errorf("%s holds %q, %v; want %q", file, got, err, holds)
	}

	if err := p.Close(); err != nil {
		t.Error(err)
	}
}

// TestOpenRefuses checks that nothing is read of a package that is not the one
// the lock names.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()

	const (
		malformed = "read the package"
		files     = "its files have the checksum"
	)

	made := lockedtest.New(t, file, []byte(holds))
	other := lockedtest.New(t, file, []byte("another\n"))
	whole := slices.Concat(made.Control, made.Data)
	sum := made.Checksum()

	for what, tc := range map[string]struct {
		lock, name, arch, want string
	}{
		"another package": {
			serve(t, slices.Concat(other.Control, other.Data), sum), name, arch,
			"its control section has the checksum",
		},
		"other files": {serve(t, slices.Concat(made.Control, other.Data), sum), name, arch, files},
		"cut short":   {serve(t, whole[:len(whole)-20], sum), name, arch, malformed},
		"no package":  {serve(t, []byte("none"), sum), name, arch, malformed},
		"no checksum": {serve(t, whole, ""), name, arch, "want one that starts with Q1"},

		"a broken checksum":   {serve(t, whole, "Q1!"), name, arch, "read the lock's checksum"},
		"a name not held":     {serve(t, whole, sum), "none", arch, "holds no package none"},
		"a platform not held": {serve(t, whole, sum), name, "riscv64", "for riscv64"},
		"no lock":             {"none", name, arch, "parse the lock"},
	} {
		p, err := open(t, tc.lock, tc.name, tc.arch)
		if err == nil || p != nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, %v; want %q", what, p, err, tc.want)
		}
	}
}
