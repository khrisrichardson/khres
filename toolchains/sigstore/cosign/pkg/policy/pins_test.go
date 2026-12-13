// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"maps"
	"slices"
	"testing"
)

// TestImageRefs checks that each image a setter pins gets every distinct reference by
// digest it is pinned to, that an image pinned by no digest is still listed, so pinned can
// fail on it, and that a setter on a registry the image transformer does not read is not.
func TestImageRefs(t *testing.T) {
	const (
		alpine = "docker.io/alpine"
		d      = "sha256:f451ed0bb366a673c00f8c785c525714aee443096c7e2376b7b98aa0b74c88d7"
	)

	refs := ImageRefs(slices.Concat(
		pin(t, "a.yaml", imageKey, "latest@"+d, "${"+wolfiBase+"}"),
		pin(t, "b.yaml", imageKey, "latest@"+d, "${"+wolfiBase+"}"),
		pin(t, cYAML, imageKey, alpine+":3.23.8@"+d, "${"+alpine+"?name:tag@digest}"),
		pin(t, cYAML, "digest", d, "${"+alpine+"@digest}"),
		pin(t, "d.yaml", "tag", "1.0", "${registry.k8s.io/pause:tag}"),
		pin(t, "e.yaml", "url", "v1@sha256:82", "${https://example.com/x}"),
		pin(t, "f.yaml", imageKey, "registry.k8s.io/kube-apiserver:v1.37.3",
			"registry.k8s.io/kube-apiserver:${https://github.com/kubernetes/kubernetes.git}"),
		pin(t, "g.yaml", "DAGGER_ENGINE", "image://registry.dagger.io/engine:v1@"+d,
			"image://registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}"),
		pin(t, "h.yaml", "uses", "actions/checkout@3d3c42e5",
			"actions/checkout@${https://github.com/actions/checkout.git?ref/hash/string}"),
	))

	want := map[string][]string{
		wolfiBase:                        {wolfiBase + ":latest@" + d},
		alpine:                           {alpine + ":3.23.8@" + d, alpine + "@" + d},
		"registry.k8s.io/pause":          nil,
		"registry.k8s.io/kube-apiserver": nil,
		"registry.dagger.io/engine":      {"registry.dagger.io/engine:v1@" + d},
	}
	if !maps.EqualFunc(refs, want, slices.Equal) {
		t.Errorf("imageRefs = %q, want %q", refs, want)
	}
}

// The nodes' last Rule, which denies every image, is the check's own default,
// so a pin no other Rule names still fails saying which file to name it in.
func TestDeniesAll(t *testing.T) {
	for _, c := range []struct {
		r    Rule
		want bool
	}{
		{Rule{Image: "*", Deny: true}, true},
		{Rule{Image: "docker.io/*", Deny: true}, false},
		{Rule{Image: "*", Skip: true}, false},
	} {
		if got := DeniesAll(c.r); got != c.want {
			t.Errorf("DeniesAll(%+v) = %v, want %v", c.r, got, c.want)
		}
	}
}

// TestArchives checks that CodeRabbit's release directory is listed once,
// however many of its archives a bare setter pins, and that its suffixed
// setters, a release asset and an image add nothing.
func TestArchives(t *testing.T) {
	const d = "0.9.9@sha256:c3ad77b04571e74ae76649bbd861fb5f74a0167f567365f39ff13f7df09c0e2d"

	got := Archives(slices.Concat(
		pin(t, "a.yaml", "X64", d, "${"+crArchive+"}"),
		pin(t, "a.yaml", "ARM64", d,
			"${https://cli.coderabbit.ai/releases/latest/coderabbit-linux-arm64.zip}"),
		pin(t, "b.yaml", "tag", "0.9.9", "${"+crArchive+":tag}"),
		pin(t, "c.yaml", imageKey, "latest@sha256:82", "${"+wolfiBase+"}"),
	))
	if want := []string{crReleases}; !slices.Equal(got, want) {
		t.Errorf("Archives() = %q; want %q", got, want)
	}

	if got := Archives(pin(t, "b.yaml", "tag", "0.9.9", "${"+crArchive+":tag}")); got != nil {
		t.Errorf("Archives(suffixed only) = %q; want none", got)
	}

	rules, _, err := Parse("apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules:\n" +
		"- image: " + crReleases + "\n  skip: true\n")
	if err != nil {
		t.Fatal(err)
	}

	if r, ok := Match(rules, crReleases); !ok || !r.Skip {
		t.Errorf("Match(%q) = %+v, %v; want the rule that skips it", crReleases, r, ok)
	}
}
