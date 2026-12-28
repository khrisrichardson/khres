// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// FuzzMatch checks that a rule with no pattern governs nothing, and that for a
// WellFormed reference, a rule naming exactly its repository governs it, and
// its repository is its own normal form.
func FuzzMatch(f *testing.F) {
	// testdata/fuzz keeps malformed references, such as one whose registry is
	// ., for which neither holds.
	for _, image := range []string{
		"registry.k8s.io/kube-apiserver:v1.37.3",
		"registry.k8s.io/kube-apiserver@sha256:0123",
		"GHCR.io/siderolabs/kubelet:v1.37.3",
		"nginx:latest",
		"index.docker.io/library/nginx:1",
		"ghcr.io/siderolabs/installer:v1.14.7",
		"localhost:5000/registry.k8s.io/kube-apiserver:v1.37",
		"localhost/a",
		"",
		"a/",
		"docker.io/./a",
	} {
		f.Add(image)
	}

	f.Fuzz(func(t *testing.T, image string) {
		if _, ok := policy.Match([]policy.Rule{{Skip: true}}, image); ok {
			t.Errorf("a rule with no pattern governs %q", image)
		}

		if policy.WellFormed(image) != nil {
			return
		}

		repo := policy.Repository(image)
		if again := policy.Repository(repo); again != repo {
			t.Fatalf("Repository(%q) = %q, but Repository(%q) = %q", image, repo, repo, again)
		}

		if _, ok := policy.Match([]policy.Rule{{Image: repo}}, image); !ok {
			t.Errorf("the rule %q does not govern %q", repo, image)
		}
	})
}
