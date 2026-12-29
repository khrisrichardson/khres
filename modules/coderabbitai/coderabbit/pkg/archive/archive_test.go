// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package archive_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/pkg/archive"
)

// cli is the release URL the tests name.
const cli = archive.Releases + "/latest/coderabbit-linux-x64.zip"

// ParseURL reads the archive of a latest-release URL, and refuses any other
// URL, such as one of a fixed version, another host, or the release
// directory's own files.
func TestParseURL(t *testing.T) {
	if got, err := archive.ParseURL(cli); err != nil || got != "coderabbit-linux-x64.zip" {
		t.Errorf("ParseURL(%q) = %q, %v; want coderabbit-linux-x64.zip", cli, got, err)
	}

	for _, bad := range []string{
		archive.Releases + "/0.9.9/coderabbit-linux-x64.zip",
		"http://" + archive.Host + "/releases/latest/coderabbit-linux-x64.zip",
		"https://example.com/releases/latest/coderabbit-linux-x64.zip",
		archive.Releases + "/latest/VERSION",
		archive.Releases + "/latest/SHA256SUMS",
		archive.Releases + "/latest/",
		cli + "?x=1",
	} {
		if got, err := archive.ParseURL(bad); err == nil {
			t.Errorf("ParseURL(%q) = %q, want an error", bad, got)
		}
	}
}
