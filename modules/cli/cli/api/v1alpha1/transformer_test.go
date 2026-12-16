// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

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
		owner, repo, asset, err := ParseURL(raw)
		if want == ([3]string{}) {
			if err == nil {
				t.Errorf("ParseURL(%q) = %q, %q, %q, want an error", raw, owner, repo, asset)
			}

			continue
		}

		if err != nil || [3]string{owner, repo, asset} != want {
			t.Errorf("ParseURL(%q) = %q, %q, %q, %v, want %q", raw, owner, repo, asset, err, want)
		}
	}
}

func TestValidNames(t *testing.T) {
	for owner, want := range map[string]bool{
		"example": true, "a-b": true, "-a": false, "a-": false, "a--b": false, "a_b": false,
		"": false, strings.Repeat("a", 39): true, strings.Repeat("a", 40): false,
	} {
		if got := ValidOwner(owner); got != want {
			t.Errorf("ValidOwner(%q) = %v, want %v", owner, got, want)
		}
	}

	for repo, want := range map[string]bool{
		"tool": true, "go.mod": true, "a_b-c": true, ".": false, "..": false, "a b": false, "": false,
	} {
		if got := ValidRepo(repo); got != want {
			t.Errorf("ValidRepo(%q) = %v, want %v", repo, got, want)
		}
	}

	for asset, want := range map[string]bool{
		"tool-linux-amd64": true, "gosec_*_linux_amd64.tar.gz": true,
		"a/b": false, "[": false, "": false,
	} {
		if got := ValidAsset(asset); got != want {
			t.Errorf("ValidAsset(%q) = %v, want %v", asset, got, want)
		}
	}
}

// TestLoadFunctionConfig loads Transformers the way the batch processor does: validated
// against the CRD schema, defaulted, then validated by Validate.
func TestLoadFunctionConfig(t *testing.T) {
	const header = "apiVersion: cli.cli.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"release URL as the name": {doc: "  name: " + tool + "\n"},
		"fields": {
			doc: "  name: tool\nspec:\n  githubRelease:\n" +
				"    {owner: example, repo: tool, asset: tool-linux-amd64}\n",
		},
		"no release": {doc: "  name: tool\n", wantErr: "spec.githubRelease.owner"},
		"bad asset": {
			doc: "  name: tool\nspec:\n  githubRelease:\n" +
				"    {owner: example, repo: tool, asset: 'a/b'}\n",
			wantErr: "spec.githubRelease.asset",
		},
		"bad filter": {
			doc:     "  name: " + tool + "\nspec:\n  filter:\n    regexp: {expr: '('}\n",
			wantErr: "spec.filter.regexp.expr",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tr := &Transformer{}

			err := framework.LoadFunctionConfig(yaml.MustParse(header+tt.doc), tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadFunctionConfig() error = %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadFunctionConfig() error = %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}

func TestPinnedAsset(t *testing.T) {
	const setter = "https://github.com/example/tool/releases/latest/download/tool-linux-amd64"

	a, ok, err := PinnedAsset(setter, "v1.14.7@sha256:82")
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
		if _, ok, err := PinnedAsset(partial, "v1.14.7"); ok || err != nil {
			t.Errorf("PinnedAsset(%q) = %v, %v; want a partial pin, not an asset or an error",
				partial, ok, err)
		}
	}

	const image = "cgr.dev/chainguard/wolfi-base"
	if _, ok, err := PinnedAsset(image, "latest@sha256:f4"); ok || err != nil {
		t.Errorf("an image setter: %v, %v; want not a release asset", ok, err)
	}

	if _, _, err := PinnedAsset(setter, "v1.14.7"); err == nil {
		t.Error("a bare setter pinned by tag alone was accepted")
	}
}

func TestPinnedAssets(t *testing.T) {
	const (
		pattern = "https://github.com/o/x/releases/latest/download/x-*.linux.tar.gz"
		plain   = "https://github.com/o/y/releases/latest/download/y-linux-amd64"
	)

	assets, err := PinnedAssets(map[string]string{
		pattern:            "v1.0.0@sha256:aa",
		pattern + "?asset": "x-v1.0.0.linux.tar.gz",
		pattern + ":tag":   "v1.0.0",
		plain:              "v2.0.0@sha256:bb",
		"docker.io/alpine": "3.23@sha256:cc",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Asset{
		{Owner: "o", Repo: "x", Name: "x-v1.0.0.linux.tar.gz", Tag: "v1.0.0", Digest: "sha256:aa"},
		{Owner: "o", Repo: "y", Name: "y-linux-amd64", Tag: "v2.0.0", Digest: "sha256:bb"},
	}
	if !slices.Equal(assets, want) {
		t.Errorf("PinnedAssets = %+v, want %+v", assets, want)
	}

	if _, err := PinnedAssets(map[string]string{pattern: "v1.0.0@sha256:aa"}); err == nil {
		t.Error("PinnedAssets named a pattern's asset with no ?asset setter")
	}
}
