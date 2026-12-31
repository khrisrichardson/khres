// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// TestMatch checks Rule matching against the semantics Talos documents for
// ImageVerificationConfig: the first matching Rule wins, only the registry and
// repository are matched, and Docker Hub references are normalized.
func TestMatch(t *testing.T) {
	const (
		k8s       = "registry.k8s.io/*"
		siderolab = "ghcr.io/siderolabs/*"
		nginx     = "docker.io/library/nginx*"
	)

	rules := []policy.Rule{
		{Image: k8s, Skip: true},
		{Image: siderolab, Deny: true},
		{Image: nginx, Skip: true},
		{Image: "library/alpine*", Deny: true},
		{Image: anyGitHub, Skip: true},
	}
	for image, want := range map[string]string{
		"registry.k8s.io/kube-apiserver:v1.37.3":              k8s,
		"registry.k8s.io/kube-apiserver@sha256:0123":          k8s,
		"ghcr.io/siderolabs/kubelet:v1.37.3":                  siderolab,
		"GHCR.io/siderolabs/kubelet:v1.37.3":                  siderolab,
		"ghcr.io/other/tool:v1":                               anyGitHub,
		"nginx:latest":                                        nginx,
		"index.docker.io/library/nginx:1":                     nginx,
		"alpine:3.23":                                         "",
		"factory.talos.dev/metal-installer/abc:v1.14.7":       "",
		"localhost:5000/registry.k8s.io/kube-apiserver:v1.37": "",
	} {
		r, ok := policy.Match(rules, image)

		got := ""
		if ok {
			got = r.Image
		}

		if got != want {
			t.Errorf("Match(%q) = %q, want %q", image, got, want)
		}
	}
}

// anyGitHub is a pattern that every image of GitHub's registry matches.
const anyGitHub = "ghcr.io/*"

// Each file's first rule governs an image, a skip only when no other file asks more of it, and
// the order the files are read in changes nothing.
func TestGovernors(t *testing.T) {
	const image = "ghcr.io/o/x"

	const nodes, own = "nodes.yaml", "own.yaml"

	skipsAll := policy.Rule{Image: anyGitHub, Skip: true, File: nodes, Line: 1}
	signs := policy.Rule{Image: image, File: nodes, Line: 2}
	ownSigns := policy.Rule{Image: "ghcr.io/o/*", File: own, Line: 1}
	ownDenies := policy.Rule{Image: image, Deny: true, File: own, Line: 2}
	ownSkips := policy.Rule{Image: image, Skip: true, File: own, Line: 3}

	type rules = []policy.Rule

	for name, tt := range map[string]struct{ nodes, own, want rules }{
		"none":                     {},
		"one file, its first":      {rules{skipsAll, signs}, nil, rules{skipsAll}},
		"two signers":              {rules{signs}, rules{ownSigns}, rules{signs, ownSigns}},
		"a skip beside a signer":   {rules{skipsAll}, rules{ownSigns}, rules{ownSigns}},
		"a skip beside a refusal":  {rules{skipsAll}, rules{ownDenies}, rules{ownDenies}},
		"a signer after its skip":  {rules{skipsAll, signs}, rules{ownSigns}, rules{ownSigns}},
		"two skips":                {rules{skipsAll}, rules{ownSkips}, rules{skipsAll, ownSkips}},
		"a rule for another image": {rules{{Image: "quay.io/*", File: nodes}}, nil, nil},
	} {
		for _, read := range []rules{
			slices.Concat(tt.nodes, tt.own), slices.Concat(tt.own, tt.nodes),
		} {
			if got := policy.Governors(read, image+":v1"); !slices.Equal(got, tt.want) {
				t.Errorf("%s: Governors(%+v) = %+v; want %+v", name, read, got, tt.want)
			}
		}
	}
}

// TestParse checks that a node's rules are found, with the line each is on.
func TestParse(t *testing.T) {
	rules, err := policy.Parse(`apiVersion: v1alpha1
kind: KubeletConfig
image: ghcr.io/siderolabs/kubelet:v1.37.3
---
apiVersion: v1alpha1
kind: UnattendedInstallConfig
installer:
  image: factory.talos.dev/metal-installer/abc:v1.14.7
---
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
- image: ghcr.io/siderolabs/*
  keyless:
    issuer: https://accounts.google.com
    subjectRegex: '@siderolabs\.com$'
`)
	if err != nil {
		t.Fatal(err)
	}

	const regex = `@siderolabs\.com$`
	if len(rules) != 1 || rules[0].Keyless == nil || rules[0].Keyless.SubjectRegex != regex {
		t.Errorf("rules = %+v", rules)
	} else if rules[0].Line != 13 {
		// Counted from the start of the file, across its documents.
		t.Errorf("the rule is on line %d, want 13", rules[0].Line)
	}
}

func TestParseUnknownField(t *testing.T) {
	_, err := policy.Parse(`apiVersion: v1alpha1
kind: KubeletConfig
image: ghcr.io/siderolabs/kubelet:v1.37.3
unknown: kept
---
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
- image: ghcr.io/siderolabs/*
  keyless:
    issuer: https://accounts.google.com
    subjectRegx: '@siderolabs\.com$'
`)
	if err == nil || !strings.Contains(err.Error(), "line 12: field subjectRegx not found") {
		t.Errorf("Parse of a misspelled key = %v, want an error naming subjectRegx", err)
	}
}
