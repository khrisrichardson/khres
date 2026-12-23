// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package releases

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// site answers each address with its body, a 404 for one it does not have, and
// a 403 for one whose body is empty.
type site map[string]string

func (s site) RoundTrip(req *http.Request) (*http.Response, error) {
	body, ok := s[req.URL.String()]
	status := http.StatusOK

	switch {
	case !ok:
		status = http.StatusNotFound
	case body == "":
		status = http.StatusForbidden
	}

	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}, nil
}

// hexOf returns the SHA-256 of body.
func hexOf(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }

// file is the file of the tests' release, and bytes what it holds.
const file, bytes = "x-linux.tar.gz", "the file"

// tag is that release's tag, and sums a file that lists checksums.
const tag, sums = "v1", "SHA256SUMS"

// siteOf returns a site with a release at v1 whose files are files, each name
// with its body, and the digest GitHub gives for file.
func siteOf(t *testing.T, github string, files map[string]string) site {
	t.Helper()

	r, s := Release{TagName: tag}, site{}

	for name, body := range files {
		a := Asset{Name: name, URL: "https://github.com/o/x/releases/download/v1/" + name}
		if name == file {
			a.Digest = github
		}

		s[a.URL], r.Assets = body, append(r.Assets, a)
	}

	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}

	s[api+"/repos/o/x/releases/tags/v1"] = string(out)

	return s
}

// Sum hashes the bytes itself, whatever is listed, and returns what each checksum
// file lists for the file, in any form such a file has.
func TestSum(t *testing.T) {
	sum, other := hexOf(bytes), hexOf("another")

	for name, tt := range map[string]struct {
		github string
		files  map[string]string
		want   []string
	}{
		"nothing listed": {},
		"GitHub":         {github: "sha256:" + other, want: []string{other}},
		"another digest": {github: "sha512:" + other},
		"a list": {
			files: map[string]string{sums: other + "  y\n" + sum + "  " + file + "\n"},
			want:  []string{sum},
		},
		"bytes, in a directory": {
			files: map[string]string{"x_checksums.txt": strings.ToUpper(sum) + " *./" + file},
			want:  []string{sum},
		},
		"bytes": {
			files: map[string]string{sums: sum + " *" + file}, want: []string{sum},
		},
		"by algorithm": {
			files: map[string]string{
				"checksums.txt": "SHA512 (" + file + ") = " + other + other + "\n" +
					"SHA256 (" + file + ") = " + sum,
			},
			want: []string{sum},
		},
		"its own": {files: map[string]string{file + ".sha256": other + "\n"}, want: []string{other}},
		"its own, beside a file whose name starts it": {
			files: map[string]string{"x-linux": "x", file + ".sha256": other}, want: []string{other},
		},
		"another's own, and signatures": {files: map[string]string{
			"y": "y", "y.sha256": "", "SHA256SUMS.sig": "", "checksums.txt.sigstore.json": "",
		}},
		"a hash alone in a list": {files: map[string]string{sums: other}},
		"a longer name":          {files: map[string]string{sums: other + "  a-" + file}},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{file: bytes}
			maps.Copy(files, tt.files)

			got, found, err := Sum(t.Context(), &http.Client{Transport: siteOf(t, tt.github, files)},
				"o/x", tag, file, "")
			if err != nil || !found || got.Digest != "sha256:"+sum {
				t.Fatalf("Sum = %+v, %v, %v; want the digest of the bytes, %s", got, found, err, sum)
			}

			listed := make([]string, 0, len(got.Listed))
			for _, l := range got.Listed {
				listed = append(listed, strings.TrimPrefix(l.Digest, "sha256:"))
			}

			if !slices.Equal(listed, tt.want) {
				t.Errorf("Listed = %v; want %v", got.Listed, tt.want)
			}
		})
	}
}

// A file whose own name looks like a list of checksums is not read as one.
func TestSumFilesLeavesOutTheFile(t *testing.T) {
	const tool = "sha256-tool.zip"

	r := Release{Assets: []Asset{{Name: tool}, {Name: sums}}}
	if got := r.sumFiles(tool); len(got) != 1 || got[0].Name != sums {
		t.Errorf("sumFiles = %v; want %s alone", got, sums)
	}
}

// No release or no such file is not found, and a release, a file or a checksum
// file that cannot be read is an error, never a digest.
func TestSumWithout(t *testing.T) {
	at := "https://github.com/o/x/releases/download/v1/"

	for name, tt := range map[string]struct {
		tag, file, refuse string
		wantErr           bool
	}{
		"no release": {tag: "v2", file: file},
		"no file":    {tag: tag, file: "z"},
		"release refused": {
			tag: tag, file: file, refuse: api + "/repos/o/x/releases/tags/" + tag, wantErr: true,
		},
		"file refused":          {tag: tag, file: file, refuse: at + file, wantErr: true},
		"checksum file refused": {tag: tag, file: file, refuse: at + sums, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := siteOf(t, "", map[string]string{file: bytes, sums: hexOf(bytes) + "  " + file})
			if tt.refuse != "" {
				s[tt.refuse] = ""
			}

			got, found, err := Sum(t.Context(), &http.Client{Transport: s}, "o/x", tt.tag, tt.file, "")
			if found || got.Digest != "" || (err != nil) != tt.wantErr {
				t.Errorf("Sum = %+v, %v, %v; want none, and an error: %v", got, found, err, tt.wantErr)
			}
		})
	}
}
