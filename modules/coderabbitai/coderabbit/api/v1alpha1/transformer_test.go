// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"strings"
	"testing"
)

// cli is the release URL the tests name.
const cli = Releases + "/latest/coderabbit-linux-x64.zip"

// ParseURL reads the archive of a latest-release URL, and refuses any other
// URL, such as one of a fixed version, another host, or the release
// directory's own files.
func TestParseURL(t *testing.T) {
	if got, err := ParseURL(cli); err != nil || got != "coderabbit-linux-x64.zip" {
		t.Errorf("ParseURL(%q) = %q, %v; want coderabbit-linux-x64.zip", cli, got, err)
	}

	for _, bad := range []string{
		Releases + "/0.9.9/coderabbit-linux-x64.zip",
		"http://" + ReleaseHost + "/releases/latest/coderabbit-linux-x64.zip",
		"https://example.com/releases/latest/coderabbit-linux-x64.zip",
		Releases + "/latest/VERSION",
		Releases + "/latest/SHA256SUMS",
		Releases + "/latest/",
		cli + "?x=1",
	} {
		if got, err := ParseURL(bad); err == nil {
			t.Errorf("ParseURL(%q) = %q, want an error", bad, got)
		}
	}
}

// Default takes the archive from the name, and Validate refuses a Transformer
// whose name gives none.
func TestDefaultValidate(t *testing.T) {
	tr := NewVirtualTransformer(cli)
	if err := tr.Default(); err != nil {
		t.Fatal(err)
	}

	if r := tr.Spec.Release; r.URL != cli || r.Archive != "coderabbit-linux-x64.zip" {
		t.Errorf("Default left release %+v", r)
	}

	if err := tr.Validate(); err != nil {
		t.Errorf("Validate = %v, want nil", err)
	}

	bad := NewVirtualTransformer(Releases + "/latest/VERSION")

	_ = bad.Default()
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "spec.release.archive") {
		t.Errorf("Validate = %v, want an error about spec.release.archive", err)
	}
}

// The schema parses from the embedded CRD.
func TestSchema(t *testing.T) {
	if s, err := (&Transformer{}).Schema(); err != nil || s == nil {
		t.Errorf("Schema = %v, %v", s, err)
	}
}
