// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// site answers each address with its body, a 404 for one it does not have, and
// keeps the token the release was asked for with.
type site struct {
	bodies map[string]string
	token  string
}

func (s *site) RoundTrip(req *http.Request) (*http.Response, error) {
	if auth := req.Header.Get("Authorization"); auth != "" {
		s.token = auth
	}

	body, ok := s.bodies[req.URL.String()]
	status := http.StatusOK

	if !ok {
		status = http.StatusNotFound
	}

	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}, nil
}

func TestSums(t *testing.T) {
	const (
		at   = "https://github.com/acme/tool/releases/download/v1/tool"
		body = "the file"
	)

	listed := "sha256:" + strings.Repeat("a", 64)
	s := &site{bodies: map[string]string{
		at: body,
		"https://api.github.com/repos/acme/tool/releases/tags/v1": `{"tag_name": "v1", "assets": [` +
			`{"name": "tool", "browser_download_url": "` + at + `", "digest": "` + listed + `"}]}`,
	}}
	client := &http.Client{Transport: s}
	file := apply.ReleaseFile{Repository: "acme/tool", Tag: "v1", Name: "tool"}

	got, ok, err := sums(t.Context(), client, file, "secret")
	if err != nil || !ok {
		t.Fatalf("sums = %v, %v", ok, err)
	}

	want := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body)))
	if got.Digest != want || len(got.Listed) != 1 || got.Listed[0].Digest != listed ||
		got.Listed[0].By == "" {
		t.Errorf("sums = %+v, want %s, and %s as GitHub lists it", got, want, listed)
	}

	if !strings.HasSuffix(s.token, " secret") {
		t.Errorf("the release was asked for with %q, want the token", s.token)
	}

	file.Name = "other"

	none, ok, err := sums(t.Context(), client, file, "")
	if err != nil || ok || !reflect.DeepEqual(none, apply.Sums{}) {
		t.Errorf("a file the release does not have = %+v, %v, %v, want not found", none, ok, err)
	}
}
