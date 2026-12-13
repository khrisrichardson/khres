// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// Shared fixture values for the validate tests.
const (
	wolfiBase = "cgr.dev/chainguard/wolfi-base"
	talosRepo = "github.com/siderolabs/talos"
	// imageKey is the key an image pin sets, and cYAML a file with more than one pin.
	imageKey = "image"
	cYAML    = "c.yaml"
	// crArchive is the setter of a CodeRabbit archive, and crReleases what a
	// rule governs for it.
	crArchive  = "https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip"
	crReleases = "cli.coderabbit.ai/releases"
)

// pin returns the pins of a pin line in file, read as workspace.Pins reads them.
func pin(t *testing.T, file, key, value, template string) []workspace.Pin {
	t.Helper()

	pins, ok := workspace.ParsePins(key + ": " + value + " # kpt-set: " + template)
	if !ok {
		t.Fatalf("not a pin: %s: %s # kpt-set: %s", key, value, template)
	}

	for i := range pins {
		pins[i].File = file
	}

	return pins
}
