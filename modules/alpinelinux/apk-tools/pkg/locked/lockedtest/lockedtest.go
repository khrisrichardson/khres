// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package lockedtest makes packages in apk's format, and the locks that name
// them, for the tests of what reads them with locked.
package lockedtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // the checksum apk names a package by
	"crypto/sha256"
	"debug/elf"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"chainguard.dev/apko/pkg/lock"
)

// Package is a package, in the two sections it is made of.
type Package struct {
	Control, Data []byte
}

// Entry is what a package holds at Name: a file of Contents, a directory when
// they are nil, or a link to Link when it is set.
type Entry struct {
	Name     string
	Contents []byte
	Link     string
}

// New returns a package that holds contents at file.
func New(t *testing.T, file string, contents []byte) *Package {
	t.Helper()

	return Holding(t, Entry{Name: file, Contents: append([]byte{}, contents...)})
}

// Holding returns a package that holds entries.
func Holding(t *testing.T, entries ...Entry) *Package {
	t.Helper()

	data := section(t, entries, true)
	sum := sha256.Sum256(data)
	info := fmt.Sprintf("pkgname = test\npkgver = 1-r0\ndatahash = %s\n", hex.EncodeToString(sum[:]))

	control := []Entry{{Name: ".PKGINFO", Contents: []byte(info)}}

	return &Package{Control: section(t, control, false), Data: data}
}

// Executable returns a program in the ELF format, with one program header, of
// kind, as elf.Prog64 holds it: that of elf.PT_INTERP is one that needs libraries.
func Executable(t *testing.T, kind uint32) []byte {
	t.Helper()

	header := elf.Header64{
		Ident: [elf.EI_NIDENT]byte{
			0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT),
		},
		Type: uint16(elf.ET_EXEC), Machine: uint16(elf.EM_X86_64), Version: uint32(elf.EV_CURRENT),
		Phoff: 64, Ehsize: 64, Phentsize: 56, Phnum: 1, Shentsize: 64,
	}

	var out bytes.Buffer

	for _, part := range []any{header, elf.Prog64{Type: kind}} {
		if err := binary.Write(&out, binary.LittleEndian, part); err != nil {
			t.Fatal(err)
		}
	}

	return out.Bytes()
}

// Checksum returns the checksum a lock names p by.
func (p *Package) Checksum() string {
	sum := sha1.Sum(p.Control) //nolint:gosec // as above

	return "Q1" + base64.StdEncoding.EncodeToString(sum[:])
}

// Serve serves body until t ends, and sets the URL of held to its address.
func Serve(t *testing.T, body []byte, held *lock.LockPkg) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	held.URL = server.URL
}

// Lock returns the lock file that holds packages.
func Lock(t *testing.T, packages ...lock.LockPkg) string {
	t.Helper()

	contents, err := json.Marshal(lock.Lock{
		Version: "v1", Contents: lock.LockContents{Packages: packages},
	})
	if err != nil {
		t.Fatal(err)
	}

	return string(contents)
}

// section returns a section of a package: a compressed archive of entries. The
// sections make one archive together, which only the last ends.
func section(t *testing.T, entries []Entry, last bool) []byte {
	t.Helper()

	var out bytes.Buffer

	z := gzip.NewWriter(&out)
	w := tar.NewWriter(z)

	for _, e := range entries {
		header := &tar.Header{Name: e.Name, Mode: 0o755, Size: int64(len(e.Contents))}

		switch {
		case e.Link != "":
			header.Typeflag, header.Linkname = tar.TypeSymlink, e.Link
		case e.Contents == nil:
			header.Typeflag = tar.TypeDir
		}

		if err := w.WriteHeader(header); err != nil {
			t.Fatal(err)
		}

		if _, err := w.Write(e.Contents); err != nil {
			t.Fatal(err)
		}
	}

	end := w.Flush
	if last {
		end = w.Close
	}

	if err := end(); err != nil {
		t.Fatal(err)
	}

	if err := z.Close(); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}
