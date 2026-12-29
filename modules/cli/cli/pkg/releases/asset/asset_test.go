// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package asset_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
)

// tool is the release download URL the tests name.
const tool = "https://github.com/example/tool/releases/latest/download/tool-linux-amd64"

func TestParseURL(t *testing.T) {
	tests := map[string][3]string{
		tool: {"example", "tool", "tool-linux-amd64"},
		"https://github.com/securego/gosec/releases/latest/download/gosec_*_linux_amd64.tar.gz": {
			"securego", "gosec", "gosec_*_linux_amd64.tar.gz",
		},
		"http://github.com/example/tool/releases/latest/download/tool":      {},
		"https://gitlab.com/example/tool/releases/latest/download/tool":     {},
		"https://github.com/example/tool/releases/download/v1.14.7/tool":    {},
		"https://github.com/example/tool/releases/latest/download/":         {},
		"https://github.com/example/tool/releases/latest/download/a/b":      {},
		"https://github.com/example/tool/releases/latest/download/tool?x=1": {},
		"https://github.com/example/tool.git":                               {},
	}
	for raw, want := range tests {
		owner, repo, name, err := asset.ParseURL(raw)
		if want == ([3]string{}) {
			if err == nil {
				t.Errorf("ParseURL(%q) = %q, %q, %q, want an error", raw, owner, repo, name)
			}

			continue
		}

		if err != nil || [3]string{owner, repo, name} != want {
			t.Errorf("ParseURL(%q) = %q, %q, %q, %v, want %q", raw, owner, repo, name, err, want)
		}
	}
}

func TestValidNames(t *testing.T) {
	for owner, want := range map[string]bool{
		"example": true, "a-b": true, "-a": false, "a-": false, "a--b": false, "a_b": false,
		"": false, strings.Repeat("a", 39): true, strings.Repeat("a", 40): false,
	} {
		if got := asset.ValidOwner(owner); got != want {
			t.Errorf("ValidOwner(%q) = %v, want %v", owner, got, want)
		}
	}

	for repo, want := range map[string]bool{
		"tool": true, "go.mod": true, "a_b-c": true, ".": false, "..": false, "a b": false, "": false,
	} {
		if got := asset.ValidRepo(repo); got != want {
			t.Errorf("ValidRepo(%q) = %v, want %v", repo, got, want)
		}
	}

	for name, want := range map[string]bool{
		"tool-linux-amd64": true, "gosec_*_linux_amd64.tar.gz": true,
		"a/b": false, "[": false, "": false,
	} {
		if got := asset.ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestPinnedAsset(t *testing.T) {
	const setter = "https://github.com/example/tool/releases/latest/download/tool-linux-amd64"

	a, ok, err := asset.PinnedAsset(setter, "v1.14.7@sha256:82")
	if err != nil || !ok {
		t.Fatalf("PinnedAsset = %v, %v", ok, err)
	}

	const want = "https://github.com/example/tool/releases/download/v1.14.7/" +
		"tool-linux-amd64"
	if got := a.URL(); got != want {
		t.Errorf("URL = %s, want %s", got, want)
	}

	if got := a.Repository(); got != "github.com/example/tool" {
		t.Errorf("Repository = %s", got)
	}

	for _, partial := range []string{setter + ":tag", setter + "@digest", setter + "?asset"} {
		if _, ok, err := asset.PinnedAsset(partial, "v1.14.7"); ok || err != nil {
			t.Errorf("PinnedAsset(%q) = %v, %v; want a partial pin, not an asset or an error",
				partial, ok, err)
		}
	}

	const image = "cgr.dev/chainguard/wolfi-base"
	if _, ok, err := asset.PinnedAsset(image, "latest@sha256:f4"); ok || err != nil {
		t.Errorf("an image setter: %v, %v; want not a release asset", ok, err)
	}

	if _, _, err := asset.PinnedAsset(setter, "v1.14.7"); err == nil {
		t.Error("a bare setter pinned by tag alone was accepted")
	}
}

func TestOf(t *testing.T) {
	const name, tag = "x.zip", "v1.0.0"

	want := asset.Asset{Owner: "o", Repo: "x", Name: name, Tag: tag, Digest: "sha256:aa"}
	if got, err := asset.Of("o/x", name, tag, want.Digest); err != nil || got != want {
		t.Errorf("Of = %+v, %v; want %+v", got, err, want)
	}

	for _, wrong := range [][2]string{{"o", name}, {"o/x/y", name}, {"o/x", "../x.zip"}} {
		if a, err := asset.Of(wrong[0], wrong[1], tag, "sha256:aa"); err == nil {
			t.Errorf("Of(%q) = %+v; want an error", wrong, a)
		}
	}
}

func TestPinnedAssets(t *testing.T) {
	const (
		pattern = "https://github.com/o/x/releases/latest/download/x-*.linux.tar.gz"
		plain   = "https://github.com/o/y/releases/latest/download/y-linux-amd64"
	)

	assets, err := asset.PinnedAssets(map[string]string{
		pattern:            "v1.0.0@sha256:aa",
		pattern + "?asset": "x-v1.0.0.linux.tar.gz",
		pattern + ":tag":   "v1.0.0",
		plain:              "v2.0.0@sha256:bb",
		"docker.io/alpine": "3.23@sha256:cc",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []asset.Asset{
		{Owner: "o", Repo: "x", Name: "x-v1.0.0.linux.tar.gz", Tag: "v1.0.0", Digest: "sha256:aa"},
		{Owner: "o", Repo: "y", Name: "y-linux-amd64", Tag: "v2.0.0", Digest: "sha256:bb"},
	}
	if !slices.Equal(assets, want) {
		t.Errorf("PinnedAssets = %+v, want %+v", assets, want)
	}

	if _, err := asset.PinnedAssets(map[string]string{pattern: "v1.0.0@sha256:aa"}); err == nil {
		t.Error("PinnedAssets named a pattern's asset with no ?asset setter")
	}
}
