// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fetch_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

// accept is the Accept header the test sends, which the server answers with.
const accept = "text/x"

// Get returns the body and header of a 200, sends the header it is given, and
// fails a 404 with ErrNotFound and a body over its limit.
func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" && r.Header.Get("Accept") == accept {
			w.Header().Set("Link", "next")
			_, _ = w.Write([]byte(accept))

			return
		}

		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	ctx := context.Background()
	header := http.Header{"Accept": {accept}}

	body, respHeader, err := fetch.Get(ctx, nil, srv.URL+"/ok", header, int64(len(accept)))
	if err != nil || string(body) != accept || respHeader.Get("Link") != "next" {
		t.Errorf("Get = %q, %v, %v", body, respHeader, err)
	}

	_, _, err = fetch.Get(ctx, nil, srv.URL+"/ok", header, int64(len(accept))-1)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("Get of a body over its limit = %v", err)
	}

	_, _, err = fetch.Get(ctx, srv.Client(), srv.URL+"/missing", nil, 1)
	if !errors.Is(err, fetch.ErrNotFound) {
		t.Errorf("Get of a 404 = %v, want ErrNotFound", err)
	}
}

// Get fails any status other than 200 or 404 with a *StatusError that carries
// the code and says whether the server failed.
func TestGetStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/unavailable" {
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	ctx := context.Background()

	var status *fetch.StatusError

	_, _, err := fetch.Get(ctx, srv.Client(), srv.URL+"/forbidden", nil, 1)
	if !errors.As(err, &status) || status.Code != http.StatusForbidden || status.ServerError() ||
		errors.Is(err, fetch.ErrNotFound) || !strings.Contains(err.Error(), "403") {
		t.Errorf("Get of a 403 = %v, want a status error that is no server error", err)
	}

	_, _, err = fetch.Get(ctx, srv.Client(), srv.URL+"/unavailable", nil, 1)
	if !errors.As(err, &status) || status.Code != http.StatusServiceUnavailable ||
		!status.ServerError() {
		t.Errorf("Get of a 503 = %v, want a server error", err)
	}
}

// A server error is a 5xx status, and no other.
func TestStatusErrorServerError(t *testing.T) {
	for code, want := range map[int]bool{
		http.StatusBadRequest:          false,
		http.StatusTooManyRequests:     false,
		http.StatusInternalServerError: true,
		http.StatusBadGateway:          true,
		599:                            true,
		600:                            false,
	} {
		if got := (&fetch.StatusError{Code: code}).ServerError(); got != want {
			t.Errorf("ServerError of %d = %t, want %t", code, got, want)
		}
	}
}

// hashed is what the files of the SHA256 tests hold.
const hashed = "a file"

// serveFiles serves hashed with its length and without it, and cut short of the
// length it gives, and returns its address.
func serveFiles(t *testing.T) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept-Encoding"); got != "identity" {
			t.Errorf("Accept-Encoding = %q, want identity", got)
		}

		switch r.URL.Path {
		case "/file":
			_, _ = w.Write([]byte(hashed))
		case "/unsized":
			_, _ = w.Write([]byte(hashed[:2]))
			_ = http.NewResponseController(w).Flush()
			_, _ = w.Write([]byte(hashed[2:]))
		case "/cut":
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte(hashed))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv.URL
}

// SHA256 hashes the bytes as sent, asks for them unencoded, and fails for a body
// over its limit, whether the server says its length or not.
func TestSHA256(t *testing.T) {
	address := serveFiles(t)
	want := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(hashed)))

	for _, path := range []string{"/file", "/unsized"} {
		got, err := fetch.SHA256(t.Context(), nil, address+path, int64(len(hashed)))
		if err != nil || got != want {
			t.Errorf("SHA256 of %s = %q, %v; want %s", path, got, err, want)
		}

		got, err = fetch.SHA256(t.Context(), nil, address+path, int64(len(hashed))-1)
		if got != "" || err == nil || !strings.Contains(err.Error(), "larger than") {
			t.Errorf("SHA256 of %s over its limit = %q, %v", path, got, err)
		}
	}
}

// SHA256 returns no digest of a body it did not read whole.
func TestSHA256Fails(t *testing.T) {
	address := serveFiles(t)

	if got, err := fetch.SHA256(t.Context(), nil, address+"/cut", 1000); got != "" ||
		!errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("SHA256 of a body cut short = %q, %v; want no digest", got, err)
	}

	// The length a server gives is enough to refuse a body, with nothing read.
	if _, err := fetch.SHA256(t.Context(), nil, address+"/cut", 99); err == nil ||
		!strings.Contains(err.Error(), "larger than") {
		t.Errorf("SHA256 of a body said to be over its limit = %v", err)
	}

	if _, err := fetch.SHA256(
		t.Context(), nil, address+"/none", 1000,
	); !errors.Is(err, fetch.ErrNotFound) {
		t.Errorf("SHA256 of a 404 = %v, want ErrNotFound", err)
	}
}

// An Authorization goes to the address asked and to where that server redirects on itself,
// and not to another host, port or scheme, while the client's own rule for redirects holds.
func TestGet_Authorization(t *testing.T) {
	const login, header = "Bearer planted", "Authorization"

	says := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(header) == login {
			_, _ = io.WriteString(w, login)
		}
	}

	other := httptest.NewServer(http.HandlerFunc(says))
	t.Cleanup(other.Close)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/port":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			says(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	// Any host below registry.example is a server of the test's.
	below := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		if to := r.URL.Query().Get("to"); to != "" {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
		} else {
			says(w, r)
		}

		return w.Result(), nil
	})}

	for address, want := range map[string]string{
		srv.URL + "/":     login,
		srv.URL + "/same": login,
		srv.URL + "/port": "",

		"https://registry.example/?to=https://registry.example/x":  login,
		"https://registry.example/?to=https://a.registry.example/": "",
		"https://registry.example/?to=http://registry.example/":    "",
	} {
		client := srv.Client()
		if strings.Contains(address, "registry.example") {
			client = below
		}

		body, _, err := fetch.Get(t.Context(), client, address, http.Header{header: {login}}, 1<<10)
		if err != nil || string(body) != want {
			t.Errorf("%s was answered with login %q, %v; want %q", address, body, err, want)
		}
	}

	if _, _, err := fetch.Get(t.Context(), srv.Client(), srv.URL+"/loop", nil, 1); err == nil ||
		!strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Errorf("a loop = %v; want it stopped", err)
	}

	stays := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	var status *fetch.StatusError
	if _, _, err := fetch.Get(t.Context(), stays, srv.URL+"/same", nil, 1); !errors.As(err, &status) ||
		status.Code != http.StatusFound {
		t.Errorf("a client that follows no redirect = %v; want the redirect", err)
	}
}

// roundTrip is a transport that answers by itself.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
