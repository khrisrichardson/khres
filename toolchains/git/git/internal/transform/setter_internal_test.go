// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// checkSetter returns the error CheckSetters reports for a resource carrying setter.
func checkSetter(setter string) error {
	node := yaml.MustParse(fmt.Sprintf("a: 1 # kpt-set: %s\n", setter))

	return NewKind().CheckSetters([]*yaml.RNode{node})
}

// TestKind_SetterLeavesReadableAndForeignSetters checks the setters the workspace carries,
// and those of the other transformers, against the unreadable-setter check.
func TestKind_SetterLeavesReadableAndForeignSetters(t *testing.T) {
	for _, setter := range []string{
		"${https://github.com/siderolabs/talos.git}",
		"${https://github.com/siderolabs/talos.git?ref/hash/short}",
		"${https://github.com/golang/go.git?ref/name/short}",
		"${https://github.com/kubernetes-sigs/kustomize.git/kustomize?semver/string}",
		"${ssh://gitlab.com/org/repo.git}",
		"${git://git.savannah.gnu.org/emacs.git}",
		// An explicit Transformer of such a URL serves these, so they are not mistakes.
		"${https://github.com/org/repo-a?semver/major.minor}",
		"${ssh://git@github.com/org/repo.git}",
		"${https://github.com/org/repo.git#main}",
		// GitHub release assets belong to the cli transformer.
		"${https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-amd64}",
		"${https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-arm64.bundle}",
		// Images, packages and Transformer names.
		"${registry.gitlab.com/org/image:tag}",
		"${ghcr.io/org/repo.git:tag}",
		"${docker.io/alpine?name:tag@digest}",
		"${https://crates.io/crates/taplo-cli?semver/minor}",
		"${https://www.npmjs.com/package/@commitlint/cli?semver/major}",
		"${https://pkgs.alpinelinux.org/packages?branch=v3.23&repo=main&name=git?branch}",
		"${https://packages.wolfi.dev/os?name=git}",
		"${https://github.com/siderolabs/talos.git?next}",
		"${github.com/org/registry.gitops}",
	} {
		assert.NoError(t, checkSetter(setter), setter)
	}
}

// TestKind_SetterFlagsUnreadableGitSetters checks that a setter naming a repository on a Git
// host in a form no Transformer can serve fails the run instead of being skipped.
func TestKind_SetterFlagsUnreadableGitSetters(t *testing.T) {
	for _, setter := range []string{
		"${github.com/siderolabs/talos.git}",
		"${GitHub.com/siderolabs/talos.git?ref/hash/short}",
		"${www.gitlab.com/org/repo.git}",
		"${git@github.com:siderolabs/talos.git}",
		"${git@salsa.debian.org:org/repo.git/sub}",
	} {
		err := checkSetter(setter)
		require.Error(t, err, setter)
		assert.Contains(t, err.Error(), "write ${https://<host>/<owner>/<repo>.git}")
	}
}

func TestKind_UnreadableSetterFailsTheRun(t *testing.T) {
	node := yaml.MustParse("a: 1 # kpt-set: ${git@github.com:org/repo.git}\n")
	rl := &framework.ResourceList{Items: []*yaml.RNode{node}}
	err := NewKind().Process(context.Background(), rl)
	require.ErrorContains(t, err, "${git@github.com:org/repo.git}")
}

func TestKind_NoHostsChecksNoSetter(t *testing.T) {
	assert.Nil(t, NewKind(WithHosts(nil)).Setter)
}
