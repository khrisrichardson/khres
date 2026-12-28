// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/npm/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/npm/cli/internal/provider"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
)

// serve serves documents by request path, recording the headers it saw.
func serve(t *testing.T, docs map[string]string) (*httptest.Server, *http.Header) {
	t.Helper()

	var seen http.Header

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()

		doc, ok := docs[r.URL.EscapedPath()]
		if !ok {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(doc))
	}))
	t.Cleanup(srv.Close)

	return srv, &seen
}

// tagged is the version the latest dist-tag names in the test document.
const tagged = "0.24.2"

func TestListSkipsDeprecatedAndMarksLatest(t *testing.T) {
	srv, seen := serve(t, map[string]string{"/markdownlint-cli2": `{
		"dist-tags": {"latest": "0.24.2", "next": "0.25.0-beta.1"},
		"versions": {
			"0.24.1": {},
			"0.24.2": {},
			"0.25.0-beta.1": {},
			"0.20.0": {"deprecated": "use a newer version"}
		},
		"time": {"created": "2021-01-01T00:00:00.000Z", "0.24.2": "2026-11-20T07:01:43.333Z"}}`})
	r := &provider.Registry{registry.Registry{URL: srv.URL, Token: "secret"}}

	got, err := r.List(context.Background(), &v1alpha1.NpmPackage{Name: "markdownlint-cli2"})
	if err != nil {
		t.Fatal(err)
	}

	versions := make([]string, 0, len(got))

	var latest string

	for _, m := range got {
		versions = append(versions, m.Version)
		if m.Latest {
			latest = m.Version
		}
	}

	slices.Sort(versions)

	if want := []string{"0.24.1", tagged, "0.25.0-beta.1"}; !slices.Equal(versions, want) {
		t.Errorf("versions = %v, want %v, without the deprecated one", versions, want)
	}

	if latest != tagged {
		t.Errorf("latest = %q, want 0.24.2", latest)
	}

	want := time.Date(2026, 11, 20, 7, 1, 43, 333000000, time.UTC)
	for _, m := range got {
		if published := m.Published; (m.Version == tagged) != published.Equal(want) ||
			m.Version != tagged && !published.IsZero() {
			t.Errorf("%s published %s; only 0.24.2 has a time, %s", m.Version, published, want)
		}
	}

	if got, want := seen.Get("Accept"), "application/json"; got != want {
		t.Errorf("Accept = %q, want %q", got, want)
	}

	if got := seen.Get("Authorization"); got != "Bearer secret" {
		t.Errorf("Authorization = %q", got)
	}
}

// A package whose every version is deprecated is withdrawn, which is said with the
// message of the latest, on one line, or alone when no version is the latest.
func TestListAllDeprecated(t *testing.T) {
	const versions = `"versions": {
		"1.0.0": {"deprecated": "old"}, "2.0.0": {"deprecated": "gone,\n  use b"}}}`

	srv, _ := serve(t, map[string]string{
		"/gone":   `{"dist-tags": {"latest": "2.0.0"}, ` + versions,
		"/silent": `{"dist-tags": {}, ` + versions,
	})

	for name, want := range map[string]string{
		"gone":   "every version is deprecated: gone, use b",
		"silent": "every version is deprecated",
	} {
		_, err := (&provider.Registry{registry.Registry{URL: srv.URL}}).List(t.Context(),
			&v1alpha1.NpmPackage{Name: name})

		withdrawn, ok := errors.AsType[*version.WithdrawnError](err)
		if !ok || withdrawn.Detail != want {
			t.Errorf("List(%s) error = %v, want it withdrawn: %q", name, err, want)
		}
	}
}

func TestListScopedPackage(t *testing.T) {
	srv, _ := serve(t, map[string]string{"/@scope%2Fname": `{
		"dist-tags": {"latest": "1.0.0"}, "versions": {"1.0.0": {}}}`})

	got, err := (&provider.Registry{registry.Registry{URL: srv.URL}}).List(context.Background(),
		&v1alpha1.NpmPackage{Name: "@scope/name"})
	if err != nil || len(got) != 1 || !got[0].Latest {
		t.Fatalf("List = %+v, %v", got, err)
	}
}

func TestListFailures(t *testing.T) {
	srv, _ := serve(t, map[string]string{"/empty": `{"dist-tags": {}, "versions": {}}`})
	for name, want := range map[string]string{
		"missing": "no package missing",
		"empty":   "has no versions",
	} {
		reg := &provider.Registry{registry.Registry{URL: srv.URL}}

		_, err := reg.List(context.Background(), &v1alpha1.NpmPackage{Name: name})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("List(%s) error = %v, want one saying %q", name, err, want)
		}
	}
}

// The registry comes from URL, then npm's own setting, then the public registry.
