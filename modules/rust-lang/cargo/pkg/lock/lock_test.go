// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package lock_test

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/lock"
)

// The crate these tests publish, its version, its own lock and what that locks.
const (
	tool    = "tool"
	version = "0.10.0"
	own     = "tool-0.10.0/Cargo.lock"
	openssl = `
[[package]]
name = "openssl"
version = "0.10.66"
source = "registry+https://github.com/rust-lang/crates.io-index"
`
)

// locked is what openssl reads as.
var locked = []lock.Package{{Name: "openssl", Version: "0.10.66"}}

// archive returns a gzipped tar archive holding files, as a .crate file does.
func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buf bytes.Buffer

	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	for _, name := range slices.Sorted(maps.Keys(files)) {
		h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name]))}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}

		if _, err := tw.Write([]byte(files[name])); err != nil {
			t.Fatal(err)
		}
	}

	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// serves answers a request with the body of its URL, and any other with not found.
type serves map[string][]byte

// RoundTrip answers r.
func (s serves) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := s[r.URL.String()]

	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}

	return &http.Response{
		StatusCode: status, Header: http.Header{}, Request: r,
		Body: io.NopCloser(bytes.NewReader(body)),
	}, nil
}

// Published reads the crate's own Cargo.lock, not one of a nested package, from the file that
// the index has the checksum of. A crate that publishes none has its own error.
func TestPublished(t *testing.T) {
	const manifest = "tool-0.10.0/Cargo.toml"

	published := archive(t, map[string]string{
		manifest: "", "tool-0.10.0/Aux/Cargo.lock": "nested", own: "version = 4\n" + openssl,
	})

	for name, tt := range map[string]struct {
		file []byte
		sum  string
		// listed is the version the index lists.
		listed string
		says   string
		none   bool
	}{
		"its lock": {file: published, listed: version},
		"no lock": {
			file: archive(t, map[string]string{manifest: ""}), listed: version, none: true,
		},
		"another file":    {file: published, sum: "bb", listed: version, says: "not the index's bb"},
		"another version": {file: published, listed: "0.9.3", says: "no version " + version},
		"no crate file":   {listed: version, says: "download the crate"},
		"no archive":      {file: []byte("x"), listed: version, says: "open the crate"},
	} {
		sum := tt.sum
		if sum == "" {
			sum = fmt.Sprintf("%x", sha256.Sum256(tt.file))
		}

		files := serves{"https://index.crates.io/to/ol/tool": []byte(
			`{"vers":"0.1.0","cksum":"aa"}` + "\n" +
				`{"vers":"` + tt.listed + `","cksum":"` + sum + `"}` + "\n")}
		if tt.file != nil {
			files["https://static.crates.io/crates/tool/tool-0.10.0.crate"] = tt.file
		}

		got, err := lock.Published(t.Context(), &http.Client{Transport: files}, tool, version)

		if errors.Is(err, lock.ErrNone) != tt.none {
			t.Errorf("%s: Published = %v; want that it publishes none: %v", name, err, tt.none)
		}

		if tt.says != "" && (err == nil || !strings.Contains(err.Error(), tt.says)) {
			t.Errorf("%s: Published = %v; want an error saying %q", name, err, tt.says)
		}

		want := locked
		if tt.says == "" && !tt.none && (err != nil || !slices.Equal(got, want)) {
			t.Errorf("%s: Published = %+v, %v; want %+v", name, got, err, want)
		}
	}

	if _, err := lock.Published(t.Context(), &http.Client{Transport: serves{}},
		tool, version); err == nil {
		t.Error("Published read a crate that the index does not have")
	}
}

// Packages keeps the crates from crates.io, by either of the sources cargo writes for it, and
// leaves out the crate itself and Git dependencies.
func TestPackages(t *testing.T) {
	got, err := lock.Packages([]byte(`version = 4

[[package]]
name = "tool"
version = "0.10.0"
` + openssl + `
[[package]]
name = "tokio"
version = "1.36.0"
source = "sparse+https://index.crates.io/"

[[package]]
name = "forked"
version = "0.1.0"
source = "git+https://example.com/forked#abc"
`))
	if err != nil {
		t.Fatal(err)
	}

	want := append(slices.Clone(locked), lock.Package{Name: "tokio", Version: "1.36.0"})
	if !slices.Equal(got, want) {
		t.Errorf("Packages = %+v, want %+v", got, want)
	}
}

// A Cargo.lock of each version cargo writes is read, and one of another is refused by its
// version, though its packages look the same.
func TestPackages_Version(t *testing.T) {
	for _, head := range []string{"", "version = 3\n", "version = 4\n"} {
		if got, err := lock.Packages([]byte(head + openssl)); err != nil || len(got) != 1 {
			t.Errorf("Packages with %q = %+v, %v; want one package", head, got, err)
		}
	}

	_, err := lock.Packages([]byte("version = 5\n" + openssl))
	if err == nil || !strings.Contains(err.Error(), "version 5, and only 1 to 4") {
		t.Errorf("Packages of version 5 = %v, want an error naming it and those known", err)
	}

	if _, err := lock.Packages([]byte("[")); err == nil {
		t.Error("Packages read what is not TOML")
	}
}

// A mirror's crate is read from where its own config.json says, checked as crates.io's is, and
// crates.io is asked for nothing, not even when the mirror sends cargo there.
func TestPublishedIn(t *testing.T) {
	const index = "https://crates.example.com/index"

	file := archive(t, map[string]string{own: "version = 4\n" + openssl})
	sum := fmt.Sprintf("%x", sha256.Sum256(file))

	line := func(sum string) []byte {
		return []byte(`{"vers":"` + version + `","cksum":"` + sum + `"}`)
	}

	const from = "https://dl.example.com"

	for name, tt := range map[string]struct{ config, sum, says string }{
		"its lock":          {config: `{"dl": "` + from + `/{crate}/{sha256-checksum}"}`},
		"another file":      {config: `{"dl": "` + from + `/file"}`, sum: "bb", says: "index's bb"},
		"a crate elsewhere": {config: `{"dl": "` + from + `"}`, says: "download the crate"},
		"crates.io's own": {
			config: `{"dl": "https://static.crates.io/crates"}`, says: "from crates.io itself",
		},
		"no address": {config: `{}`, says: "has no dl"},
		"no JSON":    {config: `<`, says: "parse " + index + "/config.json"},
		"no config":  {says: "read where the index has crates downloaded from"},
	} {
		files := serves{
			index + "/to/ol/tool":                                    line(cmp.Or(tt.sum, sum)),
			from + "/tool/" + sum:                                    file,
			from + "/file/tool/0.10.0/download":                      file,
			"https://index.crates.io/to/ol/tool":                     line(sum),
			"https://static.crates.io/crates/tool/tool-0.10.0.crate": file,
			"https://static.crates.io/crates/tool/0.10.0/download":   file,
		}
		if tt.config != "" {
			files[index+"/config.json"] = []byte(tt.config)
		}

		got, err := lock.PublishedIn(t.Context(), &http.Client{Transport: files}, index, tool, version)

		if tt.says != "" && (err == nil || !strings.Contains(err.Error(), tt.says)) {
			t.Errorf("%s: PublishedIn = %+v, %v; want an error saying %q", name, got, err, tt.says)
		}

		want := locked
		if tt.says == "" && (err != nil || !slices.Equal(got, want)) {
			t.Errorf("%s: PublishedIn = %+v, %v; want %+v", name, got, err, want)
		}
	}
}
