// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"testing"

	"dagger/generate/installs"
)

// talosRef is a release the tests pin.
const talosRef = "v1.14.8"

// github answers a request for a release as GitHub does for a repository whose
// latest release is later than the one a module pins.
type github struct{}

func (github) RoundTrip(req *http.Request) (*http.Response, error) {
	status, body := http.StatusNotFound, "{}"

	switch path.Base(req.URL.Path) {
	case "latest":
		status, body = http.StatusOK, `{"tag_name":"v1.14.9"}`
	case talosRef:
		status, body = http.StatusOK, `{"tag_name":"`+talosRef+`"}`
	case "v1.15.0-beta.0":
		status, body = http.StatusOK, `{"tag_name":"v1.15.0-beta.0","prerelease":true}`
	}

	return &http.Response{
		StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}, nil
}

// TestPinnedRelease checks that a pin behind the latest release is judged by its
// own release, which a module Tool writes may not start at.
func TestPinnedRelease(t *testing.T) {
	client := &http.Client{Transport: github{}}

	r, err := pinnedRelease(t.Context(), client, "o/x", talosRef, "")
	if err != nil || r.TagName != talosRef {
		t.Errorf("pinnedRelease = %q, %v, want %s", r.TagName, err, talosRef)
	}

	for _, tag := range []string{"v1.0.0", "v1.15.0-beta.0"} {
		_, err = pinnedRelease(t.Context(), client, "o/x", tag, "")
		if !errors.Is(err, installs.ErrUnqualified) {
			t.Errorf("pinnedRelease of %s = %v, want it not to qualify", tag, err)
		}
	}

	_, err = latestRelease(t.Context(), client, "o/x", talosRef, "")
	if !errors.Is(err, installs.ErrUnqualified) {
		t.Errorf("latestRelease of a release behind it = %v, want it not to qualify", err)
	}
}
