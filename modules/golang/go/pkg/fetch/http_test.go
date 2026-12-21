// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

	body, respHeader, err := Get(ctx, nil, srv.URL+"/ok", header, int64(len(accept)))
	if err != nil || string(body) != accept || respHeader.Get("Link") != "next" {
		t.Errorf("Get = %q, %v, %v", body, respHeader, err)
	}

	_, _, err = Get(ctx, nil, srv.URL+"/ok", header, int64(len(accept))-1)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("Get of a body over its limit = %v", err)
	}

	_, _, err = Get(ctx, srv.Client(), srv.URL+"/missing", nil, 1)
	if !errors.Is(err, ErrNotFound) {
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

	var status *StatusError

	_, _, err := Get(ctx, srv.Client(), srv.URL+"/forbidden", nil, 1)
	if !errors.As(err, &status) || status.Code != http.StatusForbidden || status.ServerError() ||
		errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "403") {
		t.Errorf("Get of a 403 = %v, want a status error that is no server error", err)
	}

	_, _, err = Get(ctx, srv.Client(), srv.URL+"/unavailable", nil, 1)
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
		if got := (&StatusError{Code: code}).ServerError(); got != want {
			t.Errorf("ServerError of %d = %t, want %t", code, got, want)
		}
	}
}
