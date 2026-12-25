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
	"encoding/base64"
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

// New returns a package that holds contents at file.
func New(t *testing.T, file string, contents []byte) *Package {
	t.Helper()

	data := section(t, file, contents, true)
	sum := sha256.Sum256(data)
	info := fmt.Sprintf("pkgname = test\npkgver = 1-r0\ndatahash = %s\n", hex.EncodeToString(sum[:]))

	return &Package{Control: section(t, ".PKGINFO", []byte(info), false), Data: data}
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

// section returns a section of a package: a compressed archive of contents at
// file. The sections make one archive together, which only the last ends.
func section(t *testing.T, file string, contents []byte, last bool) []byte {
	t.Helper()

	var out bytes.Buffer

	z := gzip.NewWriter(&out)
	w := tar.NewWriter(z)

	header := &tar.Header{Name: file, Mode: 0o755, Size: int64(len(contents))}
	if err := w.WriteHeader(header); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Write(contents); err != nil {
		t.Fatal(err)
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
