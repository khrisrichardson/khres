// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package locked_test

import (
	"bytes"
	"debug/elf"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked"
	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked/lockedtest"
)

// The package the tests read, and the one file it holds, in dir.
const (
	name  = "tool"
	arch  = "x86_64"
	dir   = "usr/bin"
	file  = dir + "/tool"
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

// binaryIn returns the program at from in a package that holds contents at file.
func binaryIn(t *testing.T, contents []byte, from string) ([]byte, error) {
	t.Helper()

	made := lockedtest.New(t, file, contents)
	lockFile := serve(t, slices.Concat(made.Control, made.Data), made.Checksum())

	held, err := locked.Find(lockFile, name, arch)
	if err != nil {
		t.Fatal(err)
	}

	return locked.Binary(t.Context(), nil, held, from)
}

// TestBinary checks that a program comes out of its package as it is there.
func TestBinary(t *testing.T) {
	t.Parallel()

	want := lockedtest.Executable(t, uint32(elf.PT_LOAD))

	got, err := binaryIn(t, want, "/"+file)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("Binary returned %d bytes, %v; want the package's %d", len(got), err, len(want))
	}
}

// TestBinaryRefuses checks that a program that needs its distribution's libraries,
// a file that is no program and one the package lacks are refused by name.
func TestBinaryRefuses(t *testing.T) {
	t.Parallel()

	for want, tc := range map[string]struct {
		contents []byte
		from     string
	}{
		"linked with libraries": {lockedtest.Executable(t, uint32(elf.PT_INTERP)), file},
		"read the binary":       {[]byte(holds), file},
		"read usr/bin/none":     {[]byte(holds), "usr/bin/none"},
	} {
		got, err := binaryIn(t, tc.contents, tc.from)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Binary returned %d bytes, %v; want an error with %q", len(got), err, want)
		}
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

// unpack returns the directory that the tests' directory of a package holding
// entries is unpacked to.
func unpack(t *testing.T, entries ...lockedtest.Entry) (string, error) {
	t.Helper()

	made := lockedtest.Holding(t, entries...)

	p, err := open(t, serve(t, slices.Concat(made.Control, made.Data), made.Checksum()), name, arch)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})

	to := t.TempDir()

	return to, p.Unpack(dir, to)
}

// TestUnpack checks that a directory is unpacked with what is below it, and
// nothing beside it, and that its files still run.
func TestUnpack(t *testing.T) {
	t.Parallel()

	to, err := unpack(t,
		lockedtest.Entry{Name: "usr"},
		lockedtest.Entry{Name: "usr/binary", Contents: []byte("beside")},
		lockedtest.Entry{Name: dir},
		lockedtest.Entry{Name: file, Contents: []byte(holds)},
		lockedtest.Entry{Name: "usr/bin/below"},
		lockedtest.Entry{Name: "usr/bin/below/empty", Contents: []byte{}},
	)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	files := os.DirFS(to)

	err = fs.WalkDir(files, ".", func(at string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		contents, err := fs.ReadFile(files, at)
		got[at] = string(contents)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := map[string]string{name: holds, "below/empty": ""}; !maps.Equal(got, want) {
		t.Errorf("unpacked %q, want %q", got, want)
	}

	info, err := fs.Stat(files, name)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("%s has the mode %v, %v; want one its owner alone may run", name, info.Mode(), err)
	}
}

// TestUnpackRefuses checks that no link is unpacked, wherever it leads, nor a
// directory the package does not have.
func TestUnpackRefuses(t *testing.T) {
	t.Parallel()

	for want, entries := range map[string][]lockedtest.Entry{
		file + " is a L":      {{Name: dir}, {Name: file, Link: "/etc/passwd"}},
		"file does not exist": {{Name: "usr"}},
		dir + " is a -------": {{Name: dir, Contents: []byte(holds)}},
	} {
		if _, err := unpack(t, entries...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want an error that says %q", err, want)
		}
	}
}
