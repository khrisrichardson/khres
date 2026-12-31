// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package roots_test

import (
	"context"
	"encoding/pem"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
)

// certificate returns that of srv, which signs itself, in PEM form.
func certificate(srv *httptest.Server) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
}

// hostOf returns the host and port of srv.
func hostOf(srv *httptest.Server) string { return strings.TrimPrefix(srv.URL, "https://") }

// A root is trusted for the host its folder names, for no other, and not where that host
// redirects to. A folder that nothing asked is named.
func TestTransport(t *testing.T) {
	const body = "planted"

	quiet := func(h http.HandlerFunc) *httptest.Server {
		srv := httptest.NewUnstartedServer(h)
		srv.Config.ErrorLog = nil
		srv.StartTLS()
		t.Cleanup(srv.Close)

		return srv
	}

	other := quiet(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
	srv := quiet(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			w.Header().Set("Location", other.URL)
			w.WriteHeader(http.StatusFound)

			return
		}

		_, _ = io.WriteString(w, body)
	})

	// Both servers have one certificate, so only the host tells them apart.
	found, err := roots.Parse(map[string]string{
		hostOf(srv) + "/ca.crt": certificate(srv), "unasked.example/ca.crt": certificate(srv),
	})
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Transport: roots.Transport{}}

	for name, tt := range map[string]struct {
		address string
		roots   *roots.Roots
		trusts  bool
	}{
		"its host":                 {srv.URL, found, true},
		"with no roots":            {srv.URL, nil, false},
		"another host":             {other.URL, found, false},
		"another that it leads to": {srv.URL + "/moved", found, false},
	} {
		req, reqErr := http.NewRequestWithContext(
			roots.With(t.Context(), tt.roots), http.MethodGet, tt.address, http.NoBody)
		if reqErr != nil {
			t.Fatal(reqErr)
		}

		resp, askErr := client.Do(req)
		if (askErr == nil) != tt.trusts ||
			askErr != nil && !strings.Contains(askErr.Error(), "certificate") {
			t.Errorf("%s: %v; want it trusted: %t", name, askErr, tt.trusts)
		}

		if askErr == nil {
			_ = resp.Body.Close()
		}
	}

	// A host with a root is not asked in the clear.
	plain, err := http.NewRequestWithContext(roots.With(t.Context(), found), http.MethodGet,
		"http://unasked.example", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	if resp, askErr := client.Do(plain); askErr == nil {
		_ = resp.Body.Close()

		t.Error("a host with a root is asked by http")
	} else if !strings.Contains(askErr.Error(), "https alone") {
		t.Errorf("asked by http: %v; want it refused before it is sent", askErr)
	}

	if got := found.Unused(); !slices.Equal(got, []string{"unasked.example"}) {
		t.Errorf("unused = %q, want the one that nothing asked", got)
	}
}

// A host with no port is the one with port 443, in any case, and no other.
func TestRoots_Of(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)

	root := certificate(srv)

	found, err := roots.Parse(map[string]string{
		"Registry.example/ca.crt": root, "Registry.example/next.crt": root,
		"b.example:443/ca.crt": root, "b.example:5000/ca.crt": root, "[::1]:5000/ca.crt": root,
	})
	if err != nil {
		t.Fatal(err)
	}

	for server, want := range map[string]int{
		"registry.example": 2, "registry.example:443": 2, "registry.example:5000": 0,
		"a.registry.example": 0, "b.example": 1, "b.example:5000": 1, "b.example:5001": 0,
		"[::1]:5000": 1, "": 0,
	} {
		got, ok := found.Of(server)
		if n := strings.Count(got, "BEGIN CERTIFICATE"); n != want || ok != (want > 0) {
			t.Errorf("Of(%q) has %d, %t; want %d", server, n, ok, want)
		}
	}

	if got := found.Unused(); len(got) > 0 {
		t.Errorf("unused = %q, want none", got)
	}

	var none *roots.Roots
	if _, ok := none.Of("registry.example"); ok || none.Unused() != nil {
		t.Error("no roots have some")
	}
}

// A folder that would count for nothing, or for another host than was meant, is refused, and
// no error holds what a file does.
func TestParse(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)

	const (
		planted = "planted"
		file    = "a.example/ca.crt"
		noHost  = "names no host"
	)

	root := certificate(srv)
	block := func(kind string) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: []byte(planted)}))
	}

	for name, tt := range map[string]struct {
		files map[string]string
		says  string
	}{
		"nothing":          {nil, "name no host"},
		"an empty folder":  {map[string]string{"a.example/": ""}, "a.example has no certificate"},
		"a file alone":     {map[string]string{"ca.crt": root}, noHost},
		"a deeper file":    {map[string]string{"a.example/b/ca.crt": root}, noHost},
		"a pattern":        {map[string]string{"*.example/ca.crt": root}, noHost},
		"an address":       {map[string]string{"https:/ca.crt": root}, noHost},
		"a user":           {map[string]string{"me@a.example/ca.crt": root}, noHost},
		"no port":          {map[string]string{"a.example:/ca.crt": root}, noHost},
		"a port too high":  {map[string]string{"a.example:65536/ca.crt": root}, noHost},
		"a client's":       {map[string]string{"a.example/client.cert": root}, "client's certificate"},
		"a client's key":   {map[string]string{"a.example/client.key": planted}, "a client's"},
		"another file":     {map[string]string{"a.example/README": planted}, "is no root certificate"},
		"no certificate":   {map[string]string{file: planted}, "holds no certificate"},
		"a broken one":     {map[string]string{file: block("CERTIFICATE")}, "can't be read"},
		"a key in its way": {map[string]string{file: root + block("X KEY")}, "something else"},
		"one host twice": {map[string]string{
			file: root, "A.example:443/ca.crt": root,
		}, "one host twice, as A.example:443 and as a.example"},
	} {
		_, err := roots.Parse(tt.files)
		if err == nil || !strings.Contains(err.Error(), tt.says) ||
			strings.Contains(err.Error(), planted) {
			t.Errorf("%s: %v, want %q", name, err, tt.says)
		}
	}
}

// folder is a certs.d whose files can be read, but for those that hold unread.
type folder map[string]string

// unread is what a file that must not be read holds, or that can't be.
const unread = "unread"

func (f folder) Glob(_ context.Context, pattern string) ([]string, error) {
	if pattern != "**" || len(f) == 0 {
		return nil, errors.New("can't be listed")
	}

	return slices.Sorted(maps.Keys(f)), nil
}

func (f folder) Contents(_ context.Context, name string) (string, error) {
	if f[name] == unread {
		return "", errors.New("can't be read")
	}

	return f[name], nil
}

// A folder's certificates are read, each for its host, and a client's key is refused unread.
func TestRead(t *testing.T) {
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)

	const file = "A.example:443/ca.crt"

	found, err := roots.Read(t.Context(), folder{"A.example:443/": "", file: certificate(srv)})
	if err != nil {
		t.Fatal(err)
	}

	if got := found.ByHost(); !maps.Equal(got, map[string]string{"a.example": certificate(srv)}) {
		t.Errorf("by host = %q", got)
	}

	// To list them asks for none.
	if got := found.Unused(); !slices.Equal(got, []string{"A.example:443"}) {
		t.Errorf("unused = %q, want the host", got)
	}

	for says, files := range map[string]folder{
		"not supported":  {"a.example/client.key": unread},
		"can't be read":  {file: unread},
		"list the":       {},
		"no certificate": {"a.example/": ""},
	} {
		if _, err := roots.Read(t.Context(), files); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%v: %v, want %q", files, err, says)
		}
	}

	var none *roots.Roots
	if none.ByHost() != nil {
		t.Error("no roots have some")
	}
}
