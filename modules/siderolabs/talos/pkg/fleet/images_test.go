// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"slices"
	"testing"
)

// classic is a node's configuration in the classic form, which names an image
// wherever that form can.
const classic = `version: v1alpha1
machine:
  type: controlplane
  kubelet:
    image: example.com/kubelet:v1
  install:
    image: example.com/installer:v1
  nodeLabels:
    image: a-label
  pods:
  - apiVersion: v1
    kind: Pod
    metadata:
      name: static
    spec:
      containers:
      - name: static
        image: example.com/static:v1
cluster:
  controlPlane:
    endpoint: https://192.0.2.1:6443
  apiServer:
    image: example.com/kube-apiserver:v1
  controllerManager:
    image: example.com/kube-controller-manager:v1
  scheduler:
    image: example.com/kube-scheduler:v1
  proxy:
    image: example.com/kube-proxy:v1
  etcd:
    image: example.com/etcd:v1
  coreDNS:
    image: example.com/coredns:v1
`

// Images finds each image a node's configuration names, in either form and in
// both at once, each once, and no image Talos fills in for a field left out.
func TestImages(t *testing.T) {
	const documents = `apiVersion: v1alpha1
kind: KubeletConfig
image: example.com/kubelet:v1
---
apiVersion: v1alpha1
kind: UnattendedInstallConfig
installer:
  image: example.com/installer:v2
---
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
- image: example.com/*
  deny: true
`

	inClassic := []string{
		"example.com/coredns:v1", "example.com/etcd:v1", "example.com/installer:v1",
		"example.com/kube-apiserver:v1", "example.com/kube-controller-manager:v1",
		"example.com/kube-proxy:v1", "example.com/kube-scheduler:v1", "example.com/kubelet:v1",
		"example.com/static:v1",
	}
	inBoth := slices.Sorted(slices.Values(append(slices.Clone(inClassic), "example.com/installer:v2")))

	for name, tc := range map[string]struct {
		contents string
		want     []string
	}{
		"documents": {documents, []string{"example.com/installer:v2", "example.com/kubelet:v1"}},
		"classic":   {classic, inClassic},
		"both":      {classic + "---\n" + documents, inBoth},
		"no image": {
			"version: v1alpha1\nmachine:\n  type: worker\n  kubelet: {}\n  install: {}\n" +
				"cluster:\n  apiServer: {}\n  etcd: {}\n  coreDNS: {}\n  proxy: {}\n", nil,
		},
	} {
		if got, err := Images(tc.contents); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: Images = %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

// Images fails on what is no node's configuration, rather than find no image.
func TestImagesFails(t *testing.T) {
	for _, contents := range []string{
		"machine: [", "apiVersion: v1alpha1\nkind: NoSuchConfig\n", deployment, "",
		RenderedHeader("f/nodes/worker/w1"),
	} {
		if got, err := Images(contents); err == nil {
			t.Errorf("Images(%q) = %q, want an error", contents, got)
		}
	}
}
