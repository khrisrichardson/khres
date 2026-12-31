// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"fmt"
	"strings"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Shared fixture values for the validate tests.
const (
	wolfiBase = "cgr.dev/chainguard/wolfi-base"
	talosRepo = "github.com/siderolabs/talos"
	// talosAsset is the setter of a file of Talos's newest release.
	talosAsset = "https://" + talosRepo + "/releases/latest/download/talosctl-linux-amd64"
	// imageKey is the key an image pin sets, and cYAML a file with more than one pin.
	imageKey = "image"
	cYAML    = "c.yaml"
	// crArchive is the setter of a CodeRabbit archive, and crReleases what a
	// rule governs for it.
	crArchive  = "https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip"
	crReleases = "cli.coderabbit.ai/releases"
	// gitTag is the purl of a tag of a repository, and version one.
	gitTag  = "pkg:github/o/r"
	version = "1.0"
	// sum is a digest, as a value fixes its content by it.
	sum = "@sha256:f451ed0bb366a673c00f8c785c525714aee443096c7e2376b7b98aa0b74c88d7"
)

// marked returns the pins of each value of values that a purl marks, as
// marker.Read reads them of a YAML file and of a Go one.
func marked(t *testing.T, values ...[2]string) (inYAML, inGo []marker.Pin) {
	t.Helper()

	var yamls, source strings.Builder

	source.WriteString("package a\n")

	for i, v := range values {
		fmt.Fprintf(&yamls, "P%d: %s # pin: %s\n", i, v[0], v[1])
		fmt.Fprintf(&source, "const p%d = %q // pin: %s\n", i, v[0], v[1])
	}

	inYAML, err := marker.Read(cYAML, yamls.String())
	if err != nil {
		t.Fatal(err)
	}

	if inGo, err = marker.Read("pinned.go", source.String()); err != nil {
		t.Fatal(err)
	}

	return inYAML, inGo
}

// pin returns the pins of a pin line in file, read as khrespins.Read reads them.
func pin(t *testing.T, file, key, value, template string) []khrespins.Pin {
	t.Helper()

	pins, ok := khrespins.Parse(key + ": " + value + " # kpt-set: " + template)
	if !ok {
		t.Fatalf("not a pin: %s: %s # kpt-set: %s", key, value, template)
	}

	for i := range pins {
		pins[i].File = file
	}

	return pins
}
