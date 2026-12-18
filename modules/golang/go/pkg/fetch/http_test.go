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

// Get returns the body and header of a 200, sends the header it is given, fails
// a 404 with ErrNotFound, and fails any other status and a body over its limit.
func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/ok" && r.Header.Get("Accept") == accept:
			w.Header().Set("Link", "next")
			_, _ = w.Write([]byte(accept))
		case r.URL.Path == "/forbidden":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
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

	_, _, err = Get(ctx, srv.Client(), srv.URL+"/forbidden", nil, 1)
	if err == nil || errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "403") {
		t.Errorf("Get of a 403 = %v", err)
	}
}
