// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"regexp"
	"testing"
)

// FuzzMatch checks that a rule with no pattern governs nothing, and that for a
// well-formed reference, one the distribution reference grammar admits, a rule
// naming exactly its repository governs it, and its repository is its own
// normal form, as ImageRefs needs: it keys an image by its repository, which
// Match normalizes again.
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
		if _, ok := Match([]Rule{{Skip: true}}, image); ok {
			t.Errorf("a rule with no pattern governs %q", image)
		}

		if !reference.MatchString(image) {
			return
		}

		repo := Repository(image)
		if again := Repository(repo); again != repo {
			t.Fatalf("Repository(%q) = %q, but Repository(%q) = %q", image, repo, repo, again)
		}

		if _, ok := Match([]Rule{{Image: repo}}, image); !ok {
			t.Errorf("the rule %q does not govern %q", repo, image)
		}
	})
}

// reference is an image reference as the distribution reference grammar
// writes one, any case allowed: an optional registry, a port, path components,
// a tag and a digest.
var reference = regexp.MustCompile(`^` +
	`(?:` + label + `(?:\.` + label + `)*(?::[0-9]+)?/)?` +
	component + `(?:/` + component + `)*` +
	`(?::[\w][\w.-]{0,127})?` +
	`(?:@[A-Za-z][A-Za-z0-9]*(?:[-_+.][A-Za-z][A-Za-z0-9]*)*:[0-9a-fA-F]{32,})?$`)

const (
	// label is a label of a registry's domain.
	label = `[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?`
	// component is a path component of a repository.
	component = `[A-Za-z0-9]+(?:(?:[._]|__|-+)[A-Za-z0-9]+)*`
)
