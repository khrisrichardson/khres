// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"
)

// pins reads the pins of lines, those that start with const from a Go file each.
func pins(t *testing.T, lines ...string) []releases.Pin {
	t.Helper()

	var all []releases.Pin

	for _, line := range lines {
		file, contents := "env.yaml", line+"\n"
		if strings.HasPrefix(line, "const ") {
			file, contents = "pinned.go", "package m\n\n"+contents
		}

		of, err := releases.Read(t.Context(), tree.Files{file: contents})
		if err != nil || len(of) == 0 {
			t.Fatalf("not a pin: %s: %v", line, err)
		}

		all = append(all, of...)
	}

	return all
}

const (
	digest   = "@sha256:" + "cf23135c4dc42f4031f6e68af92e312f2a1540c4071005d47ed82dbd58201cc3"
	cluster  = "version: %s # kpt-set: ${https://github.com/siderolabs/talos.git}"
	image    = "GHCR_IO_SIDEROLABS_TALOS: %s" + digest + " # kpt-set: ${ghcr.io/siderolabs/talos}"
	ctlAsset = "TALOSCTL: %s" + digest + " # kpt-set: " +
		"${https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-amd64}"
	ctlPackage = "PACKAGES_WOLFI_DEV_OS_NAME_TALOSCTL: %s # kpt-set: " +
		"${https://packages.wolfi.dev/os?name=talosctl}"
	clusterGo = "const talosPin = \"%s\" // pin: pkg:github/siderolabs/talos"
	imageGo   = "const imagePin = \"%s" + digest + "\" // pin: " +
		"pkg:oci/talos?repository_url=ghcr.io/siderolabs/talos"
	next = "NEXT: v1.15.0-beta.1@sha1:0589c17680e5eeec00006e2f441222b0f18c7ee9 # kpt-set: " +
		"${https://github.com/siderolabs/talos.git?next}@sha1:" +
		"${https://github.com/siderolabs/talos.git?next?ref/hash/string}"
)

func at(form, tag string) string { return strings.Replace(form, "%s", tag, 1) }

// rules returns the rule and message of each finding.
func rules(found []finding) []string {
	all := make([]string, 0, len(found))
	for _, f := range found {
		all = append(all, f.rule+": "+f.message)
	}

	return all
}

// newestPinned ends the message of a pin behind or ahead of the newest.
const newestPinned = ", the newest the clusters pin"

func TestBehind(t *testing.T) {
	// Two clusters on two releases: talosctl and the image follow the newer, and
	// The next release's pin is no cluster's.
	examined, found, err := behind(pins(t, at(cluster, "v1.13.9"), at(cluster, "v1.14.7"),
		at(image, "v1.14.7"), at(ctlAsset, "v1.14.7"), next))
	if err != nil || len(found) != 0 || len(examined) != 4 {
		t.Errorf("behind = %v, %v, %v; want 4 examined, nothing found", examined, rules(found), err)
	}

	_, found, err = behind(pins(t, at(cluster, "v1.14.7"), at(cluster, "main"),
		at(image, "v1.14.6"), at(ctlAsset, "v1.15.0")))
	if err != nil {
		t.Fatalf("behind: %v", err)
	}

	want := []string{
		`pin-is-not-a-release: version pins "main", not a Talos release`,
		"release-behind: GHCR_IO_SIDEROLABS_TALOS pins Talos v1.14.6, not v1.14.7" + newestPinned,
		"release-behind: TALOSCTL pins Talos v1.15.0, not v1.14.7" + newestPinned,
	}
	if got := rules(found); !slices.Equal(got, want) {
		t.Errorf("behind found %q, want %q", got, want)
	}

	// With no cluster release there is nothing to compare with.
	if _, _, err := behind(pins(t, at(image, "v1.14.7"))); err == nil {
		t.Error("behind with no cluster release: no error")
	}

	if _, _, err := behind(pins(t, at(cluster, "main"))); err == nil {
		t.Error("behind with no cluster release but a branch: no error")
	}
}

// talosctl's binary follows the clusters' release, and stands in for it where no
// pin names the Talos repository.
func TestBehindTalosctl(t *testing.T) {
	for name, tt := range map[string]struct {
		pins []releases.Pin
		want []string
	}{
		"a package alone":      {pins(t, at(ctlPackage, "1.15.0-r0")), nil},
		"a release file alone": {pins(t, at(ctlAsset, "v1.15.0")), nil},
		"a package with an image of its release": {
			pins(t, at(ctlPackage, "1.15.0-r2"), at(image, "v1.15.0")), nil,
		},
		"a package with an image behind it": {
			pins(t, at(image, "v1.14.8"), at(ctlPackage, "1.15.0-r0")),
			[]string{
				"release-behind: GHCR_IO_SIDEROLABS_TALOS pins Talos v1.14.8, not v1.15.0" + newestPinned,
			},
		},
		"an image in Go behind a cluster in Go": {
			pins(t, at(clusterGo, "v1.15.0"), at(imageGo, "v1.14.8")),
			[]string{"release-behind: imagePin pins Talos v1.14.8, not v1.15.0" + newestPinned},
		},
		"a package behind a cluster": {
			pins(t, at(ctlPackage, "1.14.8-r0"), at(cluster, "v1.15.0")),
			[]string{
				"release-behind: PACKAGES_WOLFI_DEV_OS_NAME_TALOSCTL pins Talos v1.14.8, not v1.15.0" +
					newestPinned,
			},
		},
	} {
		examined, found, err := behind(tt.pins)
		if err != nil || len(examined) != len(tt.pins) || !slices.Equal(rules(found), tt.want) {
			t.Errorf("%s: behind = %v, %q, %v; want every pin examined and %q",
				name, examined, rules(found), err, tt.want)
		}
	}
}
