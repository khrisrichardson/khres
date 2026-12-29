// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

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
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// An archive is read at the version asked for, whatever release its address names,
// with the digest that release's SHA256SUMS records beside that of its bytes.
func TestSums(t *testing.T) {
	const body, address = "the archive", v1alpha1.Releases + "/latest/x.zip"

	recorded := strings.Repeat("a", 64)
	served := map[string]string{
		"/latest/x.zip": "another", "/1.2.3/x.zip": body, "/1.2.3/SHA256SUMS": recorded + "  ./x.zip\n",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if served[r.URL.Path] == "" {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(served[r.URL.Path]))
	}))
	t.Cleanup(srv.Close)

	read := sums(&provider.HTTP{Client: srv.Client(), Releases: srv.URL})

	got, ok, err := read(t.Context(), address, "1.2.3")
	if want := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body))); err != nil || !ok ||
		got.Digest != want || len(got.Listed) != 1 ||
		got.Listed[0] != (apply.Listed{By: "SHA256SUMS", Digest: "sha256:" + recorded}) {
		t.Errorf("sums = %+v, %v, %v, want %s, and what SHA256SUMS lists", got, ok, err, want)
	}

	if got, ok, err := read(t.Context(), address, "9.9.9"); err != nil || ok {
		t.Errorf("a version the host lacks = %+v, %v, %v, want not found", got, ok, err)
	}

	if got, ok, err := read(t.Context(), srv.URL+"/latest/x.zip", "1.2.3"); err == nil {
		t.Errorf("another host's archive = %+v, %v, want an error", got, ok)
	}
}

// An archive is dated at the version asked for, whatever release its address names.
func TestDates(t *testing.T) {
	const address = v1alpha1.Releases + "/latest/x.zip"

	published := time.Date(2026, 12, 8, 20, 49, 30, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/1.2.3/x.zip":
			w.Header().Set("Last-Modified", published.Format(http.TimeFormat))
		case "/1.2.4/x.zip":
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	read := dates(&provider.HTTP{Client: srv.Client(), Releases: srv.URL})

	if at, err := read(t.Context(), address, "1.2.3"); err != nil || !at.Equal(published) {
		t.Errorf("dates = %v, %v, want %v", at, err, published)
	}

	for what, asked := range map[string][2]string{
		"a version with no date":   {address, "1.2.4"},
		"a version the host lacks": {address, "9.9.9"},
		"no version":               {address, "../1.2.3"},
		"another host's archive":   {srv.URL + "/latest/x.zip", "1.2.3"},
	} {
		if at, err := read(t.Context(), asked[0], asked[1]); err == nil {
			t.Errorf("%s = %v, want an error", what, at)
		}
	}
}

func TestRegistered(t *testing.T) {
	if apply.RegisteredArchives()[v1alpha1.ReleaseHost] == nil {
		t.Errorf("nothing reads the archives of %s", v1alpha1.ReleaseHost)
	}

	if apply.RegisteredArchiveDates()[v1alpha1.ReleaseHost] == nil {
		t.Errorf("nothing dates the archives of %s", v1alpha1.ReleaseHost)
	}
}
