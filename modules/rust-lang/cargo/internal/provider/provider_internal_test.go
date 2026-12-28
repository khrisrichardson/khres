// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"slices"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	kversion "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/api/v1alpha1"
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

	if got := seen.Get("User-Agent"); got != cmp.Or(userAgent(), "Go-http-client/1.1") {
		t.Errorf("User-Agent = %q", got)
	}
}

// A client is named by its main module's path and version, and a program with
// no main module path sends no name of its own.
func TestUserAgentOf(t *testing.T) {
	const tools = "example.com/tools"

	for _, c := range []struct {
		module debug.Module
		want   string
	}{
		{debug.Module{Path: tools, Version: "v1.2.0"}, tools + " v1.2.0"},
		{debug.Module{Path: tools, Version: "(devel)"}, tools + " (devel)"},
		{debug.Module{Path: tools}, tools},
		{debug.Module{}, ""},
	} {
		if got := userAgentOf(c.module); got != c.want {
			t.Errorf("userAgentOf(%+v) = %q, want %q", c.module, got, c.want)
		}
	}
}

func TestListFailures(t *testing.T) {
	srv, _ := index(t, map[string]string{
		"/ya/nk/yanked":  `{"name":"yanked","vers":"1.0.0","yanked":true}` + "\n",
		"/ba/dj/badjson": "not json\n",
		"/em/pt/empty":   "",
	})
	// Only a crate the index has versions of, every one yanked, is withdrawn.
	for name, withdrawn := range map[string]bool{
		"missing": false, "yanked": true, "badjson": false, "empty": false,
	} {
		_, err := (&Index{URL: srv.URL}).List(t.Context(), &v1alpha1.Crate{Name: name})
		if _, ok := errors.AsType[*kversion.WithdrawnError](err); err == nil || ok != withdrawn {
			t.Errorf("List(%s) error = %v; want one, withdrawn: %t", name, err, withdrawn)
		}
	}
}

func TestYanked(t *testing.T) {
	srv, _ := index(t, map[string]string{"/ta/pl/taplo-cli": `{"vers":"0.10.0","yanked":false}
{"vers":"0.10.1","yanked":true}
`})
	x := &Index{URL: srv.URL}

	for version, want := range map[string]struct{ yanked, ok bool }{
		"0.10.0": {false, true}, "0.10.1": {true, true}, "0.11.0": {false, false},
	} {
		yanked, ok, err := x.Yanked(t.Context(), "taplo-cli", version)
		if err != nil || yanked != want.yanked || ok != want.ok {
			t.Errorf("Yanked(%s) = %v, %v, %v; want %+v", version, yanked, ok, err, want)
		}
	}

	if _, _, err := x.Yanked(t.Context(), "missing", "1.0.0"); !errors.Is(err, fetch.ErrNotFound) {
		t.Errorf("a crate the index lacks = %v, want fetch.ErrNotFound", err)
	}
}
