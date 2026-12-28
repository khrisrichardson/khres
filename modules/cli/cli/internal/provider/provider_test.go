// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/cli/cli/internal/provider"
)

const (
	digestA = "sha256:" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB = "sha256:" + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	// first is the address of the first page of example/tool's releases.
	first = "https://api.github.com/repos/example/tool/releases?per_page=100"
	// second is the address of the page after it.
	second = first + "&page=2"
	// toolRepo is the repository the tests list.
	toolRepo = "tool"
)

// pages answers each address with its page of releases, linking the first to
// the second, and records the token each request carried.
type pages struct {
	body   map[string]string
	tokens []string
}

func (p *pages) RoundTrip(req *http.Request) (*http.Response, error) {
	p.tokens = append(p.tokens, req.Header.Get("Authorization"))
	body, ok := p.body[req.URL.String()]

	resp := &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{},
		Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}
	if !ok {
		resp.StatusCode, resp.Status = http.StatusNotFound, "404 Not Found"
	}

	if req.URL.String() == first && p.body[second] != "" {
		resp.Header.Set("Link", `<`+second+`>; rel="next", <`+second+`>; rel="last"`)
	}

	return resp, nil
}

// lister returns a GitHub lister whose client reads the given pages.
func lister(p *pages) *provider.GitHub {
	return &provider.GitHub{Client: &http.Client{Transport: p}, Token: "t"}
}

func TestList(t *testing.T) {
	const (
		amd64 = `{"name":"tool-linux-amd64","digest":"`
		arm64 = `{"name":"tool-linux-arm64","digest":"`
	)

	p := &pages{body: map[string]string{
		first: `[` +
			`{"tag_name":"v1.15.0","draft":true,"assets":[` + amd64 + digestA + `"}]},` +
			`{"tag_name":"v1.15.0-beta.1","prerelease":true,"assets":[` + amd64 + digestA + `"}]},` +
			`{"tag_name":"v1.14.7","published_at":"2026-12-09T10:08:22Z","assets":[` +
			amd64 + digestB + `"},` + arm64 + digestA + `"}]}]`,
		second: `[` +
			`{"tag_name":"v1.14.6","assets":[{"name":"tool-linux-amd64","digest":null}]},` +
			`{"tag_name":"v1.14.5","assets":[` +
			`{"name":"tool-darwin-amd64","digest":"` + digestA + `"}]},` +
			`{"tag_name":"v1.14.4","assets":[` + amd64 + digestA + `"}]}]`,
	}}
	r := &v1alpha1.GitHubRelease{Owner: "example", Repo: toolRepo, Asset: "tool-linux-amd64"}

	got, err := lister(p).List(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	// The draft, the release without a digest and the one without the asset are no
	// candidates; the second page is read.
	if len(got) != 3 || got[0].Tag != "v1.15.0-beta.1" || !got[0].Prerelease ||
		got[1].Tag != "v1.14.7" || got[1].Digest != digestB || got[1].Asset != r.Asset ||
		got[2].Tag != "v1.14.4" {
		t.Errorf("List = %+v, want v1.15.0-beta.1, v1.14.7 with its amd64 digest, v1.14.4", got)
	}

	if want := time.Date(2026, 12, 9, 10, 8, 22, 0, time.UTC); !got[1].Published.Equal(want) {
		t.Errorf("v1.14.7 published %s, want %s", got[1].Published, want)
	}

	if m := got[1].GetMetadata(); m[":tag"] != "v1.14.7" || m["@digest"] != digestB {
		t.Errorf("GetMetadata = %v", m)
	}

	for _, token := range p.tokens {
		if token != "Bearer t" {
			t.Errorf("a request carried %q, want the token", token)
		}
	}
}

func TestListFails(t *testing.T) {
	tests := map[string]struct{ page, asset, want string }{
		"ambiguous pattern": {
			page: `[{"tag_name":"v1","assets":[{"name":"tool-a","digest":"` + digestA + `"},` +
				`{"name":"tool-b","digest":"` + digestB + `"}]}]`,
			asset: "tool-*", want: "both match",
		},
		"no candidate": {
			page:  `[{"tag_name":"v1","assets":[{"name":"other","digest":"` + digestA + `"}]}]`,
			asset: "tool-linux-amd64", want: "no published release",
		},
		"a short digest": {
			page:  `[{"tag_name":"v1","assets":[{"name":"tool","digest":"sha256:aa"}]}]`,
			asset: "tool", want: "no published release",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r := &v1alpha1.GitHubRelease{Owner: "example", Repo: toolRepo, Asset: tt.asset}

			_, err := lister(&pages{body: map[string]string{first: tt.page}}).
				List(context.Background(), r)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("List error = %v, want one about %q", err, tt.want)
			}
		})
	}
}

func TestListReportsMissingRepository(t *testing.T) {
	r := &v1alpha1.GitHubRelease{Owner: "x", Repo: "y", Asset: "z"}

	_, err := lister(&pages{}).List(context.Background(), r)
	if err == nil || !strings.Contains(err.Error(), "x/y: no such repository") {
		t.Errorf("List error = %v, want the missing repository", err)
	}
}
