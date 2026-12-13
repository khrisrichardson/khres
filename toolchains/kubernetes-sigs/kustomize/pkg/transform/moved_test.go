// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

func TestApplySetters_MovedTag(t *testing.T) {
	var (
		was       = strings.Repeat("a", 40)
		now       = strings.Repeat("b", 40)
		oldDigest = strings.Repeat("c", 64)
		newDigest = strings.Repeat("d", 64)
	)

	const (
		repo  = "https://github.com/org/repo.git"
		image = "cgr.dev/org/image"
		// The image setter suffixes that name both the tag and its digest.
		tagDigest     = ":tag@digest"
		nameTagDigest = "?name:tag@digest"
	)

	gitPin := func(tag, commit string) string {
		return "  pin: " + tag + "@sha1:" + commit +
			" # kpt-set: ${" + repo + "}@sha1:${" + repo + "?ref/hash/string}\n"
	}
	imagePin := func(tag, digest string) string {
		return "  pin: " + tag + "@sha256:" + digest + " # kpt-set: ${" + image + "}\n"
	}
	manifest := func(pin string) *yaml.RNode {
		return yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cm\ndata:\n" + pin)
	}
	gitEngine := func(tag, commit string, mutable bool) *BaseEngine[metaRef] {
		return &BaseEngine[metaRef]{
			Name:        repo,
			MutableTags: mutable,
			// As the git/git transformer declares them.
			TagSuffixes:     []string{"?ref/name/short", "?ref/name/string"},
			ContentSuffixes: []string{"?ref/hash/short", "?ref/hash/string"},
			Status: &version.Status[metaRef]{Resolved: &version.Version[metaRef]{
				Value: tag,
				Data:  metaRef{name: tag, meta: map[string]string{"?ref/hash/string": commit}},
			}},
		}
	}
	// A pin that holds only a commit, as a GitHub Action's does.
	commitPin := func(commit string) string {
		return "  pin: " + commit + " # kpt-set: ${" + repo + "?ref/hash/string}\n"
	}
	commitEngine := func(commit string, mutable bool, tagged func(string) bool) *BaseEngine[metaRef] {
		e := gitEngine("v1.1.0", commit, mutable)
		e.Tagged = tagged

		return e
	}
	taggedAt := func(commits ...string) func(string) bool {
		return func(c string) bool { return slices.Contains(commits, c) }
	}
	namedPin := func(suffix, value string) string {
		return "  pin: " + value + " # kpt-set: ${" + image + suffix + "}\n"
	}
	namedEngine := func(tag, digest string) *BaseEngine[metaRef] {
		return &BaseEngine[metaRef]{
			Name: image,
			// As the go-containerregistry transformer declares them.
			TagSuffixes:     []string{":tag", tagDigest, "?name:tag", nameTagDigest},
			ContentSuffixes: []string{"@digest", tagDigest, "?name@digest", nameTagDigest},
			Status: &version.Status[metaRef]{Resolved: &version.Version[metaRef]{
				Value: tag,
				Data: metaRef{name: tag, meta: map[string]string{
					nameTagDigest: image + ":" + tag + "@sha256:" + digest,
					tagDigest:     tag + "@sha256:" + digest,
				}},
			}},
		}
	}
	imageEngine := func(tag, digest string, mutable bool) *BaseEngine[string] {
		return &BaseEngine[string]{
			Name:        image,
			MutableTags: mutable,
			ValueFn:     func(string) string { return tag + "@sha256:" + digest },
			Status:      &version.Status[string]{Resolved: &version.Version[string]{Value: tag}},
		}
	}

	for name, tc := range map[string]struct {
		apply   func(*yaml.RNode) error
		pin     string
		want    string
		failure string
	}{
		"a Git tag moved": {
			apply: func(n *yaml.RNode) error {
				_, err := gitEngine("v1.0.0", now, false).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin: gitPin("v1.0.0", was), failure: "tag v1.0.0 moved from " + was + " to " + now,
		},
		"a new Git tag": {
			apply: func(n *yaml.RNode) error {
				_, err := gitEngine("v1.1.0", now, false).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin: gitPin("v1.0.0", was), want: "v1.1.0@sha1:" + now,
		},
		"a tag moved off a pinned commit": {
			apply: func(n *yaml.RNode) error {
				_, err := commitEngine(now, false, taggedAt(now)).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin: commitPin(was), failure: "no tag names " + was + " any more",
		},
		"a new tag, pinned by its commit": {
			apply: func(n *yaml.RNode) error {
				_, err := commitEngine(now, false, taggedAt(was, now)).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin: commitPin(was), want: now,
		},
		"a pinned commit whose tags move on purpose": {
			apply: func(n *yaml.RNode) error {
				_, err := commitEngine(now, true, taggedAt(now)).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin: commitPin(was), want: now,
		},
		"a pinned commit whose tags the engine cannot list": {
			apply: func(n *yaml.RNode) error {
				_, err := commitEngine(now, false, nil).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin: commitPin(was), want: now,
		},
		"an image tag moved": {
			apply: func(n *yaml.RNode) error {
				_, err := imageEngine("v1", newDigest, false).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin: imagePin("v1", oldDigest), failure: "tag v1 moved",
		},
		"an image tag moved, pinned with its name": {
			apply: func(n *yaml.RNode) error {
				_, err := namedEngine("v1", newDigest).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin:     namedPin(nameTagDigest, image+":v1@sha256:"+oldDigest),
			failure: "tag v1 moved from sha256:" + oldDigest + " to sha256:" + newDigest,
		},
		"an image tag moved, pinned as tag@digest": {
			apply: func(n *yaml.RNode) error {
				_, err := namedEngine("v1", newDigest).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin:     namedPin(tagDigest, "v1@sha256:"+oldDigest),
			failure: "tag v1 moved",
		},
		"a new image tag, pinned with its name": {
			apply: func(n *yaml.RNode) error {
				_, err := namedEngine("v2", newDigest).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin:  namedPin(nameTagDigest, image+":v1@sha256:"+oldDigest),
			want: image + ":v2@sha256:" + newDigest,
		},
		"an image tag that moves on purpose": {
			apply: func(n *yaml.RNode) error {
				_, err := imageEngine("latest", newDigest, true).ApplySetters([]*yaml.RNode{n}, nil)

				return err
			},
			pin:  imagePin("latest", oldDigest),
			want: "latest@sha256:" + newDigest,
		},
	} {
		t.Run(name, func(t *testing.T) {
			node := manifest(tc.pin)

			err := tc.apply(node)
			if tc.failure != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.failure)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, dataField(t, node, "pin"))
		})
	}
}

// A tag follows the last colon that follows the last slash, so a registry's
// port is not taken for one.
func TestTagOf(t *testing.T) {
	for ref, want := range map[string]string{
		"v1.2.3":                    "v1.2.3",
		"refs/tags/v1.2.3":          "refs/tags/v1.2.3",
		"cgr.dev/org/image:v1":      "v1",
		"registry:5000/org/image":   "registry:5000/org/image",
		"registry:5000/org/img:2.0": "2.0",
	} {
		assert.Equal(t, want, tagOf(ref), ref)
	}
}
