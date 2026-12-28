// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// FilesIn finds each hand-written YAML file with a policy, and none that a
// generator writes, that only mentions the kind, or that is not YAML.
func TestFilesIn(t *testing.T) {
	const config = "apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules: []\n"

	got, err := policy.FilesIn(t.Context(), tree.Files{
		".gitattributes": "gen.yaml linguist-generated\n",
		"b.yaml":         config,
		"a/policy.yml":   config + "---\n" + config,
		"gen.yaml":       config,
		"other.yaml":     "apiVersion: v2\nkind: ImageVerificationConfig\n",
		"notes.md":       config,
	})
	if want := []string{"a/policy.yml", "b.yaml"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("FilesIn = %q, %v; want %q", got, err, want)
	}

	if _, err := policy.FilesIn(t.Context(), tree.Files{
		"bad.yaml": "kind: [\n---\nkind: ImageVerificationConfig\n",
	}); err == nil {
		t.Error("FilesIn read a file that is no YAML")
	}
}
