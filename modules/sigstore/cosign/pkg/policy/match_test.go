// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"strings"
	"testing"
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

	rules := []Rule{
		{Image: k8s, Skip: true},
		{Image: siderolab, Deny: true},
		{Image: nginx, Skip: true},
		{Image: "library/alpine*", Deny: true},
		{Image: "ghcr.io/*", Skip: true},
	}
	for image, want := range map[string]string{
		"registry.k8s.io/kube-apiserver:v1.37.3":              k8s,
		"registry.k8s.io/kube-apiserver@sha256:0123":          k8s,
		"ghcr.io/siderolabs/kubelet:v1.37.3":                  siderolab,
		"GHCR.io/siderolabs/kubelet:v1.37.3":                  siderolab,
		"ghcr.io/other/tool:v1":                               "ghcr.io/*",
		"nginx:latest":                                        nginx,
		"index.docker.io/library/nginx:1":                     nginx,
		"alpine:3.23":                                         "",
		"factory.talos.dev/metal-installer/abc:v1.14.7":       "",
		"localhost:5000/registry.k8s.io/kube-apiserver:v1.37": "",
	} {
		r, ok := Match(rules, image)

		got := ""
		if ok {
			got = r.Image
		}

		if got != want {
			t.Errorf("Match(%q) = %q, want %q", image, got, want)
		}
	}
}

// TestParse checks that a node's rules, with the line each is on, and every
// image it pins are found.
func TestParse(t *testing.T) {
	rules, images, err := Parse(`apiVersion: v1alpha1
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

	want := []string{
		"ghcr.io/siderolabs/kubelet:v1.37.3",
		"factory.talos.dev/metal-installer/abc:v1.14.7",
	}
	if len(images) != len(want) || images[0] != want[0] || images[1] != want[1] {
		t.Errorf("images = %q, want %q", images, want)
	}
}

func TestParseUnknownField(t *testing.T) {
	_, _, err := Parse(`apiVersion: v1alpha1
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
