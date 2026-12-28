// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
)

// cli is the release URL the tests name.
const cli = v1alpha1.Releases + "/latest/coderabbit-linux-x64.zip"

// ParseURL reads the archive of a latest-release URL, and refuses any other
// URL, such as one of a fixed version, another host, or the release
// directory's own files.
func TestParseURL(t *testing.T) {
	if got, err := v1alpha1.ParseURL(cli); err != nil || got != "coderabbit-linux-x64.zip" {
		t.Errorf("ParseURL(%q) = %q, %v; want coderabbit-linux-x64.zip", cli, got, err)
	}

	for _, bad := range []string{
		v1alpha1.Releases + "/0.9.9/coderabbit-linux-x64.zip",
		"http://" + v1alpha1.ReleaseHost + "/releases/latest/coderabbit-linux-x64.zip",
		"https://example.com/releases/latest/coderabbit-linux-x64.zip",
		v1alpha1.Releases + "/latest/VERSION",
		v1alpha1.Releases + "/latest/SHA256SUMS",
		v1alpha1.Releases + "/latest/",
		cli + "?x=1",
	} {
		if got, err := v1alpha1.ParseURL(bad); err == nil {
			t.Errorf("ParseURL(%q) = %q, want an error", bad, got)
		}
	}
}

// Default takes the archive from the name, and Validate refuses a Transformer
// whose name gives none.
func TestDefaultValidate(t *testing.T) {
	tr := v1alpha1.NewVirtualTransformer(cli)
	if err := tr.Default(); err != nil {
		t.Fatal(err)
	}

	if r := tr.Spec.Release; r.URL != cli || r.Archive != "coderabbit-linux-x64.zip" {
		t.Errorf("Default left release %+v", r)
	}

	if err := tr.Validate(); err != nil {
		t.Errorf("Validate = %v, want nil", err)
	}

	bad := v1alpha1.NewVirtualTransformer(v1alpha1.Releases + "/latest/VERSION")

	_ = bad.Default()
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "spec.release.archive") {
		t.Errorf("Validate = %v, want an error about spec.release.archive", err)
	}
}
