// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// pins reads one pin from each line.
func pins(t *testing.T, lines ...string) []khrespins.Pin {
	t.Helper()

	var all []khrespins.Pin

	for _, line := range lines {
		p, ok := khrespins.Parse(line)
		if !ok {
			t.Fatalf("not a pin: %s", line)
		}

		all = append(all, p...)
	}

	return all
}

const (
	digest   = "@sha256:" + "cf23135c4dc42f4031f6e68af92e312f2a1540c4071005d47ed82dbd58201cc3"
	cluster  = "version: %s # kpt-set: ${https://github.com/siderolabs/talos.git}"
	image    = "GHCR_IO_SIDEROLABS_TALOS: %s" + digest + " # kpt-set: ${ghcr.io/siderolabs/talos}"
	ctlAsset = "TALOSCTL: %s" + digest + " # kpt-set: " +
		"${https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-amd64}"
	next = "NEXT: v1.15.0-beta.1 # kpt-set: ${https://github.com/siderolabs/talos.git?next}"
)

func at(form, tag string) string { return strings.Replace(form, "%s", tag, 1) }

func TestBehind(t *testing.T) {
	// Two clusters on two releases: talosctl and the image follow the newer, and
	// The next release's pin is no cluster's.
	if err := behind(pins(t, at(cluster, "v1.13.9"), at(cluster, "v1.14.7"),
		at(image, "v1.14.7"), at(ctlAsset, "v1.14.7"), next)); err != nil {
		t.Errorf("behind = %v", err)
	}

	err := behind(pins(t, at(cluster, "v1.14.7"), at(image, "v1.14.6"), at(ctlAsset, "v1.15.0")))
	for _, want := range []string{
		"GHCR_IO_SIDEROLABS_TALOS pins Talos v1.14.6, not v1.14.7",
		"TALOSCTL pins Talos v1.15.0, not v1.14.7",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("behind = %v, want %q", err, want)
		}
	}

	if err := behind(pins(t, at(image, "v1.14.7"))); err == nil {
		t.Error("behind with no cluster release: no error")
	}
}
