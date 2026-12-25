// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// kubernetesVersion is the Kubernetes version the test configurations pin.
const kubernetesVersion = "v1.37.3"

// kubelet is the kubelet image at kubernetesVersion.
const kubelet = "ghcr.io/siderolabs/kubelet:" + kubernetesVersion

// installer is an Image Factory installer image at Talos v1.14.7.
const installer = "factory.talos.dev/metal-installer/abc:v1.14.7"

func TestTag(t *testing.T) {
	for ref, want := range map[string]string{
		kubelet:                                  kubernetesVersion,
		kubelet + "@sha256:" + hex64:             kubernetesVersion,
		installer + "@sha256:" + hex64:           "v1.14.7",
		"localhost:5000/kubelet":                 "",
		"localhost:5000/kubelet@sha256:" + hex64: "",
		"kubelet":                                "",
	} {
		if got := tag(ref); got != want {
			t.Errorf("tag(%q) = %q; want %q", ref, got, want)
		}
	}
}

// hex64 stands in for a SHA-256 digest.
var hex64 = strings.Repeat("0", 64)

func TestVersions(t *testing.T) {
	rendered := `version: v1alpha1
machine:
  type: worker
---
apiVersion: v1alpha1
kind: UnattendedInstallConfig
installer:
  image: ` + installer + `@sha256:` + hex64 + `
---
apiVersion: v1alpha1
kind: KubeletConfig
image: ` + kubelet + `
`

	talos, kubernetes, err := versions(rendered)
	if err != nil || talos != "v1.14.7" || kubernetes != kubernetesVersion {
		t.Errorf("versions = %q, %q, %v; want v1.14.7, v1.37.3", talos, kubernetes, err)
	}

	for why, contents := range map[string]string{
		"no installer": "apiVersion: v1alpha1\nkind: KubeletConfig\nimage: " + kubelet + "\n",
		"no kubelet": "apiVersion: v1alpha1\nkind: UnattendedInstallConfig\n" +
			"installer:\n  image: ghcr.io/siderolabs/installer:v1.14.7\n",
		"untagged kubelet": "apiVersion: v1alpha1\nkind: UnattendedInstallConfig\n" +
			"installer:\n  image: ghcr.io/siderolabs/installer:v1.14.7\n---\n" +
			"apiVersion: v1alpha1\nkind: KubeletConfig\nimage: ghcr.io/siderolabs/kubelet\n",
		"bad YAML": "kind: [",
	} {
		if _, _, err := versions(contents); err == nil {
			t.Errorf("versions accepted a configuration with %s", why)
		}
	}
}

func TestTypedDocument(t *testing.T) {
	const timeSync = "apiVersion: v1alpha1\nkind: TimeSyncConfig\nenabled: true\n"
	if err := typedDocument(timeSync); err != nil {
		t.Errorf("typed document: %v", err)
	}

	for why, contents := range map[string]string{
		"a legacy patch": "machine:\n  time:\n    disabled: false\n",
		"no kind":        "apiVersion: v1alpha1\n",
		"two documents":  "apiVersion: v1alpha1\nkind: A\n---\napiVersion: v1alpha1\nkind: B\n",
		"no document":    "",
		"a YAML error":   "kind: [",
	} {
		if err := typedDocument(contents); err == nil {
			t.Errorf("typedDocument accepted %s", why)
		}
	}
}

// A fleet's document may set a node's role alone; one that sets more is named
// with what else it sets, and a cluster template's patch may not set one.
func TestFleetDocument(t *testing.T) {
	const role = "version: v1alpha1\nmachine:\n  type: worker\n"

	for contents, want := range map[string]string{
		role:                                    "",
		typedPatch:                              "",
		legacyPatch:                             "legacy v1alpha1",
		role + "  time:\n    disabled: false\n": "sets machine.time besides machine.type",
	} {
		err := fleetDocument(contents)
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("fleetDocument(%q) = %v, want %q", contents, err, want)
		}
	}

	if typedDocument(role) == nil {
		t.Error("typedDocument accepted a patch that sets a role")
	}
}

// TestDiscoveryPatch writes the DiscoveryServiceConfig talosctl gen config
// names, pointed at the run's own discovery service.
func TestDiscoveryPatch(t *testing.T) {
	got, err := discoveryPatch("http://discovery:3000")

	const want = "apiVersion: v1alpha1\nkind: DiscoveryServiceConfig\nname: default\n" +
		"endpoint: http://discovery:3000\n"
	if err != nil || got != want {
		t.Errorf("discoveryPatch = %q, %v; want %q", got, err, want)
	}
}

// A step that refuses what it is given is quoted, or known by its status when it
// says nothing. One that crashed or was killed says nothing of what it was given,
// so it is no refusal but could not run.
func TestRefusalOf(t *testing.T) {
	const unsupported = "unsupported Kubernetes version"

	for name, tc := range map[string]struct {
		code         int
		stderr, want string
		fails        string
	}{
		"accepted":       {0, "a warning\n", "", ""},
		"refused":        {1, "  " + unsupported + "\n", unsupported, ""},
		"refused, mute":  {1, " \n", "exited 1", ""},
		"a crash":        {2, "panic: oh no\n", "", "panic: oh no"},
		"killed":         {137, "", "", "exited 137"},
		"no such binary": {127, "", "", "exited 127"},
	} {
		got, err := refusalOf(tc.code, tc.stderr)
		if got != tc.want || (err != nil) != (tc.fails != "") ||
			err != nil && !strings.Contains(err.Error(), tc.fails) {
			t.Errorf("%s: got %q, %v; want %q, an error with %q", name, got, err, tc.want, tc.fails)
		}
	}
}

// A node configuration that pins no versions is a finding at its file.
func TestNodeVersions(t *testing.T) {
	const file = "fleets/f/rendered/worker/w1.yaml"

	_, _, unpinned := nodeVersions(file, "apiVersion: v1alpha1\nkind: TimeSyncConfig\nenabled: true\n")
	if len(unpinned) != 1 || unpinned[0].file != file || unpinned[0].rule != ruleNodePinsNoVersions {
		t.Errorf("nodeVersions = %+v, want %s at %s", unpinned, ruleNodePinsNoVersions, file)
	}
}
