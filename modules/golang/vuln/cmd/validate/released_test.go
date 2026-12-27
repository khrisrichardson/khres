// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"
)

// Fixtures of a release and its images.
const (
	repository = "owner/name"
	tagged     = "v1.0.0"
	imageName  = "ghcr.io/owner/tool"
)

// hexDigest is a SHA-256 in hexadecimal, and imageRef imageName at it.
var (
	hexDigest = strings.Repeat("a", 64)
	imageRef  = imageName + "@sha256:" + hexDigest
)

// bundled returns a Sigstore bundle, on one line, of an in-toto statement whose
// subject is subject, in JSON.
func bundled(subject string) string {
	statement := `{"_type":"https://in-toto.io/Statement/v1","subject":` + subject +
		`,"predicateType":"https://slsa.dev/provenance/v1","predicate":{"buildDefinition":{}}}`

	return `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","dsseEnvelope":{"payload":"` +
		base64.StdEncoding.EncodeToString([]byte(statement)) + `"}}` + "\n"
}

// named returns a statement's subject of one image, name at digest.
func named(name, digest string) string {
	return `[{"name":"` + name + `","digest":{"sha256":"` + digest + `"}}]`
}

// A release's images are what its provenance is of, one bundle to a line.
func TestSubjects(t *testing.T) {
	second := strings.Repeat("b", 64)

	got, err := subjects(bundled(named(imageName, hexDigest)) + "\n" + bundled(named("other", second)))
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{imageRef, "other@sha256:" + second}; !slices.Equal(got, want) {
		t.Errorf("subjects = %q, want %q", got, want)
	}
}

// Provenance that does not name what it is of is refused, one line of it as much as
// all, since an image left out would go unscanned and unsaid.
func TestSubjectsRefuses(t *testing.T) {
	whole := bundled(named(imageName, hexDigest))

	for name, contents := range map[string]string{
		"empty":           "\n",
		"no bundle":       whole + "not JSON\n",
		"no envelope":     whole + "{}\n",
		"no subject":      whole + bundled("[]"),
		"no name":         whole + bundled(named("", hexDigest)),
		"no SHA-256":      whole + bundled(`[{"name":"x","digest":{"sha1":"`+hexDigest[:40]+`"}}]`),
		"a short SHA-256": whole + bundled(named(imageName, hexDigest[:12])),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := subjects(contents); err == nil {
				t.Errorf("subjects = %q, want an error", got)
			}
		})
	}
}

// Only the files named as provenance are read, each of which must have a digest, and a
// release with none is refused.
func TestProvenanceOf(t *testing.T) {
	provenance := releases.Asset{Name: "tool.intoto.jsonl", Digest: "sha256:" + hexDigest}
	other := releases.Asset{Name: "tool.tar.gz", Digest: "sha256:" + hexDigest}

	got, err := provenanceOf(&releases.Release{Assets: []releases.Asset{other, provenance}})
	if err != nil || !slices.Equal(got, []releases.Asset{provenance}) {
		t.Errorf("provenanceOf = %+v, %v, want the provenance alone", got, err)
	}

	_, err = provenanceOf(&releases.Release{Assets: []releases.Asset{other}})
	if !errors.Is(err, errNoProvenance) {
		t.Errorf("without provenance: %v, want %v", err, errNoProvenance)
	}

	undigested := releases.Asset{Name: provenance.Name}
	if _, err = provenanceOf(&releases.Release{
		Assets: []releases.Asset{provenance, undigested},
	}); err == nil {
		t.Error("provenance with no digest was accepted")
	}
}

// answer is a client's transport that answers each address of a map with its body, and
// any other with a 404.
type answer map[string]string

func (a answer) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := http.StatusNotFound, ""
	if b, ok := a[r.URL.Path]; ok {
		status, body = http.StatusOK, b
	}

	return &http.Response{
		StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: r,
	}, nil
}

// A tag names its release, no tag the latest, and one that is not there is refused.
func TestReleaseOf(t *testing.T) {
	const at = "/repos/" + repository + "/releases/"

	client := &http.Client{Transport: answer{
		at + "latest":         `{"tag_name":"v2.0.0"}`,
		at + "tags/" + tagged: `{"tag_name":"` + tagged + `"}`,
	}}

	for tag, want := range map[string]string{"": "v2.0.0", tagged: tagged} {
		got, err := releaseOf(t.Context(), client, repository, tag, "")
		if err != nil || got.TagName != want {
			t.Errorf("releaseOf(%q) = %q, %v, want %q", tag, got.TagName, err, want)
		}
	}

	for _, repo := range []string{repository, "owner/none"} {
		tag := ""
		if repo == repository {
			tag = "v3.0.0"
		}

		if _, err := releaseOf(t.Context(), client, repo, tag, ""); !errors.Is(err, errNoRelease) {
			t.Errorf("releaseOf(%q, %q) = %v, want %v", repo, tag, err, errNoRelease)
		}
	}
}

// What the scan finds is said of the image, once however many of its binaries reach it,
// with what fixes it when a tagged release does, and a scan that read no binary is
// refused.
func TestImageReaches(t *testing.T) {
	want := []ImageVulnerability{
		{imageRef, go1, "m", "v1.20.2"},
		{imageRef, go4, "stdlib", "go1.27.4"},
		{Image: imageRef, Vulnerability: go2},
	}

	got, err := imageReaches(imageRef, "### a\n"+stream+"### b\n"+stream)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("imageReaches = %+v, %v, want %+v", got, err, want)
	}

	if _, err = imageReaches(imageRef, ""); !errors.Is(err, errNoBinary) {
		t.Errorf("no binary: %v, want %v", err, errNoBinary)
	}

	if _, err = imageReaches(imageRef, "### a\n"+stream+"### b\n"); err == nil {
		t.Error("a binary govulncheck wrote nothing of was accepted")
	}
}

// An image's executables that are no Go binary are listed, since govulncheck reads
// none of them. The Go binary beside them is not, nor is a file nothing runs.
func TestListOthers(t *testing.T) {
	const (
		tool  = "ko-app/tool"
		shell = "bin/a shell"
		data  = "etc/certificates"
	)

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()

	for _, path := range []string{tool, shell, data} {
		if err = os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if err = os.Symlink(self, filepath.Join(root, tool)); err != nil {
		t.Fatal(err)
	}

	for path, mode := range map[string]os.FileMode{shell: 0o700, data: 0o600} {
		if err = os.WriteFile(filepath.Join(root, path), []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}

	for name, c := range map[string]struct {
		paths []string
		want  string
	}{
		"a Go binary and data": {[]string{"etc", data, "ko-app", tool}, ""},
		"another executable":   {[]string{shell, data, tool}, "/" + shell + "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			list := filepath.Join(t.TempDir(), "list")
			if err := os.WriteFile(list, []byte(strings.Join(c.paths, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			//nolint:gosec // G204: the script is a constant, and the paths are under t.TempDir
			out, err := exec.CommandContext(t.Context(), "sh", "-c", listOthers, "list", root, list).
				Output()
			if err != nil {
				t.Fatal(err)
			}

			if got := string(out); got != c.want {
				t.Errorf("listed %q, want %q", got, c.want)
			}
		})
	}
}
