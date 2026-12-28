// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider_test

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/internal/provider"
)

const (
	archive = "coderabbit-linux-x64.zip"
	sum     = "c3ad77b04571e74ae76649bbd861fb5f74a0167f567365f39ff13f7df09c0e2d"
	version = "0.9.9"
)

// published is when the fake release host says the archive was last modified.
var published = time.Date(2026, 12, 8, 20, 49, 30, 0, time.UTC)

// releases serves a release directory as CodeRabbit lays one out, with files.
func releases(t *testing.T, files map[string]string) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Last-Modified", published.Format(http.TimeFormat))
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return srv.URL
}

// layout is a release directory with version 0.9.9 and its SHA256SUMS.
func layout(sums string) map[string]string {
	return map[string]string{
		"/latest/VERSION":             version + "\n",
		"/" + version + "/SHA256SUMS": sums,
		"/" + version + "/" + archive: "zip",
	}
}

// List returns the newest release, with the digest SHA256SUMS records of the
// archive and the archive's Last-Modified.
func TestList(t *testing.T) {
	sums := strings.Repeat("0", 64) + "  ./VERSION\n" + sum + "  ./" + archive + "\n"
	h := &provider.HTTP{Releases: releases(t, layout(sums))}

	got, err := h.List(t.Context(), &v1alpha1.Release{Archive: archive})
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[0].Tag != version || got[0].Digest != "sha256:"+sum ||
		!got[0].Published.Equal(published) {
		t.Errorf("List = %+v; want %s@sha256:%s, published %s", got, version, sum, published)
	}
}

// List fails on an archive SHA256SUMS records no sha256 digest of, and on a
// release host that names no version.
func TestList_Fails(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no digest":  layout(sum + "  ./coderabbit-linux-arm64.zip\n"),
		"bad digest": layout("abc  ./" + archive + "\n"),
		"no VERSION": {},
		"bad VERSION": {
			"/latest/VERSION":         "0.9.9 extra\n",
			"/0.9.9 extra/SHA256SUMS": sum + "  ./" + archive + "\n",
			"/0.9.9 extra/" + archive: "zip",
		},
	} {
		h := &provider.HTTP{Releases: releases(t, files)}
		if got, err := h.List(t.Context(), &v1alpha1.Release{Archive: archive}); err == nil {
			t.Errorf("%s: List = %+v, want an error", name, got)
		}
	}
}

// Sum hashes the archive of the release asked for, whether or not SHA256SUMS
// records the same digest, and says so when there is no such archive.
func TestSum(t *testing.T) {
	zipped := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("zip")))
	h := &provider.HTTP{Releases: releases(t, layout(sum+"  ./"+archive+"\n"))}

	digest, recorded, ok, err := h.Sum(t.Context(), version, archive)
	if err != nil || !ok || digest != zipped || recorded != "sha256:"+sum {
		t.Errorf("Sum = %s, %s, %v, %v; want %s and %s", digest, recorded, ok, err, zipped, sum)
	}

	if _, _, ok, err := h.Sum(t.Context(), "0.9.8", archive); ok || err != nil {
		t.Errorf("Sum of no release = %v, %v; want not found", ok, err)
	}
}

// Sum fails when what the release records of its archive can't be read, when the
// host refuses the archive, and for a name that leaves the release's directory.
func TestSum_Fails(t *testing.T) {
	unrecorded := layout("")
	delete(unrecorded, "/"+version+"/SHA256SUMS")

	for name, tt := range map[string]struct {
		files            map[string]string
		version, archive string
	}{
		"no digest":       {layout(sum + "  ./other.zip\n"), version, archive},
		"no SHA256SUMS":   {unrecorded, version, archive},
		"another path":    {layout(""), "../" + version, archive},
		"no archive name": {layout(sum + "  ./SHA256SUMS\n"), version, "SHA256SUMS"},
	} {
		h := &provider.HTTP{Releases: releases(t, tt.files)}
		if _, _, ok, err := h.Sum(t.Context(), tt.version, tt.archive); err == nil || ok {
			t.Errorf("%s: Sum = %v, %v, want an error", name, ok, err)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	h := &provider.HTTP{Releases: srv.URL}
	if _, _, ok, err := h.Sum(t.Context(), version, archive); err == nil || ok {
		t.Errorf("a refused archive: Sum = %v, %v, want an error", ok, err)
	}
}
