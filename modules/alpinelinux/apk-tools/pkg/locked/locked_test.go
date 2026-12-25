// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package locked_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // the checksum apk names a package by
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked"
)

// The package the tests read, and the one file it holds.
const (
	name    = "tool"
	version = "1.2.3-r0"
	arch    = "x86_64"
	file    = "usr/bin/tool"
	holds   = "a tool\n"
)

// section returns a section of a package: a compressed archive of one file.
func section(t *testing.T, path, contents string, last bool) []byte {
	t.Helper()

	var out bytes.Buffer

	z := gzip.NewWriter(&out)
	w := tar.NewWriter(z)

	header := &tar.Header{Name: path, Mode: 0o755, Size: int64(len(contents))}
	if err := w.WriteHeader(header); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Write([]byte(contents)); err != nil {
		t.Fatal(err)
	}

	// Only the last section ends the archive the sections make together.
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

// control returns the control section of a package whose data section is data.
func control(t *testing.T, data []byte) []byte {
	t.Helper()

	sum := sha256.Sum256(data)

	return section(t, ".PKGINFO", fmt.Sprintf("pkgname = %s\npkgver = %s\narch = %s\ndatahash = %s\n",
		name, version, arch, hex.EncodeToString(sum[:])), false)
}

// checksum returns the checksum a lock names a package by whose control section
// is control.
func checksum(control []byte) string {
	sum := sha1.Sum(control) //nolint:gosec // as above

	return "Q1" + base64.StdEncoding.EncodeToString(sum[:])
}

// serve returns a lock that names the package at a server of body by sum.
func serve(t *testing.T, body []byte, sum string) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	return fmt.Sprintf(`{"version": "v1", "contents": {"packages": [
		{"name": %q, "url": %q, "version": "9", "architecture": "aarch64", "checksum": "Q1"},
		{"name": %q, "url": %q, "version": %q, "architecture": %q, "checksum": %q}
	]}}`, name, server.URL+"/other", name, server.URL, version, arch, sum)
}

// TestOpen checks that a package's file reads as the package holds it.
func TestOpen(t *testing.T) {
	t.Parallel()

	data := section(t, file, holds, true)
	head := control(t, data)

	p, err := locked.Open(t.Context(), nil,
		serve(t, slices.Concat(head, data), checksum(head)), name, arch)
	if err != nil {
		t.Fatal(err)
	}

	got, err := fs.ReadFile(p, file)
	if err != nil || string(got) != holds {
		t.Errorf("%s holds %q, %v; want %q", file, got, err, holds)
	}

	if p.Version != version {
		t.Errorf("its version is %s, want %s", p.Version, version)
	}

	if err := p.Close(); err != nil {
		t.Error(err)
	}
}

// TestOpenRefuses checks that nothing is read of a package that is not the one
// the lock names.
func TestOpenRefuses(t *testing.T) {
	t.Parallel()

	data, other := section(t, file, holds, true), section(t, file, "another\n", true)
	head := control(t, data)
	whole := slices.Concat(head, data)

	for what, tc := range map[string]struct {
		lock, name, arch, want string
	}{
		"another package": {
			serve(t, slices.Concat(control(t, other), other), checksum(head)), name, arch,
			"its control section has the checksum",
		},
		"other files": {
			serve(t, slices.Concat(head, other), checksum(head)), name, arch,
			"its files have the checksum",
		},
		"cut short": {
			serve(t, whole[:len(whole)-20], checksum(head)), name, arch, "read the package",
		},
		"no package":          {serve(t, []byte("none"), checksum(head)), name, arch, "read the package"},
		"no checksum":         {serve(t, whole, ""), name, arch, "want one that starts with Q1"},
		"a broken checksum":   {serve(t, whole, "Q1!"), name, arch, "read the lock's checksum"},
		"a name not held":     {serve(t, whole, checksum(head)), "none", arch, "holds no package none"},
		"a platform not held": {serve(t, whole, checksum(head)), name, "riscv64", "for riscv64"},
		"no lock":             {"none", name, arch, "parse the lock"},
	} {
		p, err := locked.Open(t.Context(), nil, tc.lock, tc.name, tc.arch)
		if err == nil || p != nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, %v; want %q", what, p, err, tc.want)
		}
	}
}
