// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/toolchains/rust-lang/cargo/api/v1alpha1"
)

// index serves index files by request path, recording the headers it saw.
func index(t *testing.T, files map[string]string) (*httptest.Server, *http.Header) {
	t.Helper()

	var seen http.Header

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()

		file, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(file))
	}))
	t.Cleanup(srv.Close)

	return srv, &seen
}

func TestListSkipsYanked(t *testing.T) {
	const file = `{"name":"taplo-cli","vers":"0.9.3","yanked":false}
{"name":"taplo-cli","vers":"0.10.0","yanked":false,"pubtime":"2025-05-23T02:55:51Z"}
{"name":"taplo-cli","vers":"0.10.1","yanked":true}
`

	srv, seen := index(t, map[string]string{"/ta/pl/taplo-cli": file})

	got, err := (&Index{URL: srv.URL}).List(context.Background(), &v1alpha1.Crate{Name: "taplo-cli"})
	if err != nil {
		t.Fatal(err)
	}

	versions := make([]string, 0, len(got))
	for _, m := range got {
		versions = append(versions, m.Version)
	}

	if want := []string{"0.9.3", "0.10.0"}; !slices.Equal(versions, want) {
		t.Errorf("versions = %v, want %v, without the yanked one", versions, want)
	}
	// A line with a publication time gives it; an older line without one, none.
	if want := time.Date(2025, 5, 23, 2, 55, 51, 0, time.UTC); !got[0].Published.IsZero() ||
		!got[1].Published.Equal(want) {
		t.Errorf("published = %s, %s; want none, then %s", got[0].Published, got[1].Published, want)
	}

	if got := seen.Get("User-Agent"); got != userAgent {
		t.Errorf("User-Agent = %q", got)
	}
}

func TestListFailures(t *testing.T) {
	srv, _ := index(t, map[string]string{
		"/ya/nk/yanked":  `{"name":"yanked","vers":"1.0.0","yanked":true}` + "\n",
		"/ba/dj/badjson": "not json\n",
	})
	for _, name := range []string{"missing", "yanked", "badjson"} {
		if _, err := (&Index{URL: srv.URL}).List(context.Background(),
			&v1alpha1.Crate{Name: name}); err == nil {
			t.Errorf("List(%s) succeeded", name)
		}
	}
}
