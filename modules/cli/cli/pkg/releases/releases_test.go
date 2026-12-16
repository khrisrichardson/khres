// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package releases

import (
	"context"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
)

const (
	digestA = "sha256:" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB = "sha256:" + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// roundTrip answers every request with status and body.
type roundTrip struct {
	status int
	body   string
	path   string
	auth   string
	link   string
}

func (rt *roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.path = req.URL.Path
	rt.auth = req.Header.Get("Authorization")

	return &http.Response{
		StatusCode: rt.status,
		Status:     http.StatusText(rt.status),
		Header:     http.Header{"Link": {rt.link}},
		Body:       io.NopCloser(strings.NewReader(rt.body)),
		Request:    req,
	}, nil
}

func TestLatest(t *testing.T) {
	rt := &roundTrip{status: http.StatusOK, body: `{"tag_name":"v1.2.3","assets":[
		{"name":"x-linux-amd64","digest":"` + digestA + `"},
		{"name":"x-linux-amd64.sigstore.json","digest":"` + digestB + `"},
		{"name":"x-linux-arm64","digest":"sha256:aa"},
		{"name":"notes.txt"}]}`}

	r, found, err := Latest(context.Background(), &http.Client{Transport: rt}, "o/x", "t")
	if err != nil || !found {
		t.Fatalf("Latest = %v, %v", found, err)
	}

	if rt.path != "/repos/o/x/releases/latest" || rt.auth != "Bearer t" {
		t.Errorf("asked for %s with %q", rt.path, rt.auth)
	}

	if r.TagName != "v1.2.3" {
		t.Errorf("TagName = %q", r.TagName)
	}
	// The asset with a short digest has none a pin may hold.
	want := map[string]string{"x-linux-amd64": digestA, "x-linux-amd64.sigstore.json": digestB}
	if got := r.Digests(); !maps.Equal(got, want) {
		t.Errorf("Digests = %v, want %v", got, want)
	}
}

func TestLatestNone(t *testing.T) {
	client := &http.Client{Transport: &roundTrip{status: http.StatusNotFound}}
	if _, found, err := Latest(context.Background(), client, "o/x", ""); err != nil || found {
		t.Errorf("Latest of a repository with no release = %v, %v", found, err)
	}

	client = &http.Client{Transport: &roundTrip{status: http.StatusForbidden}}
	if _, _, err := Latest(context.Background(), client, "o/x", ""); err == nil {
		t.Error("Latest took a 403 for an answer")
	}
}

func TestList(t *testing.T) {
	rt := &roundTrip{status: http.StatusOK, body: `[{"tag_name":"v2","draft":true},
		{"tag_name":"v1","prerelease":true}]`}

	got, err := List(context.Background(), &http.Client{Transport: rt}, "o/x", "t")
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 || !got[0].Draft || !got[1].Prerelease {
		t.Errorf("List = %+v", got)
	}

	if rt.path != "/repos/o/x/releases" || rt.auth != "Bearer t" {
		t.Errorf("asked for %s with %q", rt.path, rt.auth)
	}

	rt.link = `<https://example.com/next>; rel="next"`
	if _, err := List(context.Background(), &http.Client{Transport: rt}, "o/x", "t"); err == nil {
		t.Error("List followed a next page outside the API")
	}
}

func TestValidDigest(t *testing.T) {
	for d, want := range map[string]bool{
		digestA: true, "sha256:aa": false, "sha512:" + digestA[7:]: false,
		"sha256:" + strings.ToUpper(digestA[7:]): false, "": false,
	} {
		if got := ValidDigest(d); got != want {
			t.Errorf("ValidDigest(%q) = %v, want %v", d, got, want)
		}
	}
}
