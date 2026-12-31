// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// FilesIn finds each hand-written YAML file with a policy, however YAML may write its kind,
// and none that a generator writes, that is an example's or a test's, that only mentions the
// kind, or that is not YAML.
func TestFilesIn(t *testing.T) {
	const config = "apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules: []\n"

	got, err := policy.FilesIn(t.Context(), tree.Files{
		".gitattributes": "gen.yaml linguist-generated\n",
		"b.yaml":         config,
		"a/policy.yml":   config + "---\n" + config,
		"gen.yaml":       config,
		"other.yaml":     "apiVersion: v2\nkind: ImageVerificationConfig\n",
		"notes.md":       config,

		"examples/skip.yaml":   config,
		"a/testdata/skip.yaml": config,

		"c/crlf.yaml":    strings.ReplaceAll(config, "\n", "\r\n"),
		"c/comment.yaml": "apiVersion: v1alpha1\nkind: ImageVerificationConfig # who signs\n",
		"c/flow.yaml":    `{"apiVersion": "v1alpha1", "kind": "ImageVerificationConfig"}`,
		"c/quoted.yaml":  "apiVersion: v1alpha1\nkind: \"ImageVerificationConfig\"\n",
	})
	if want := []string{
		"a/policy.yml", "b.yaml", "c/comment.yaml", "c/crlf.yaml", "c/flow.yaml", "c/quoted.yaml",
	}; err != nil || !slices.Equal(got, want) {
		t.Errorf("FilesIn = %q, %v; want %q", got, err, want)
	}

	if _, err := policy.FilesIn(t.Context(), tree.Files{
		"bad.yaml": "kind: [\n---\nkind: ImageVerificationConfig\n",
	}); err == nil {
		t.Error("FilesIn read a file that is no YAML")
	}
}
