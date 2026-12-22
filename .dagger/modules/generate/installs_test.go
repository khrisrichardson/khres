// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"testing"
)

const (
	talosRepo   = "https://github.com/siderolabs/talos"
	talosCommit = "e3d06c54ff647f9d532478881b710e6d02f25853"
	talosRef    = "v1.14.8"
	xnet        = "golang.org/x/net"
	xnetFix     = "v0.64.0"
)

// talosSource and talosRelease are talosctl built from source and installed
// from its release assets.
var (
	talosSource = tool{
		Install: installSource, Repo: talosRepo, Ref: talosRef, Commit: talosCommit, Bin: "talosctl",
	}
	talosRelease = tool{
		Install: installRelease, Repo: talosRepo, Ref: talosRef, Bin: "talosctl",
		Release: "siderolabs/talos", Assets: []asset{
			{talosRef + "@sha256:aa", "talosctl-linux-amd64"},
			{talosRef + "@sha256:bb", "talosctl-linux-arm64"},
		},
	}
)

const (
	sourcePin = "GITHUB_COM_SIDEROLABS_TALOS_GIT: " + talosRef + "@sha1:" + talosCommit +
		" # pin: pkg:github/siderolabs/talos" +
		" # kpt-set: ${https://github.com/siderolabs/talos.git}@sha1:" +
		"${https://github.com/siderolabs/talos.git?ref/hash/string}"
	releasePins = "GITHUB_COM_SIDEROLABS_TALOS_RELEASES_LATEST_DOWNLOAD_TALOSCTL_LINUX_AMD64: " +
		talosRef + "@sha256:aa # pin: pkg:github/siderolabs/talos?file_name=talosctl-linux-amd64" +
		" # kpt-set: " +
		"${https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-amd64}\n" +
		"GITHUB_COM_SIDEROLABS_TALOS_RELEASES_LATEST_DOWNLOAD_TALOSCTL_LINUX_ARM64: " +
		talosRef + "@sha256:bb # pin: pkg:github/siderolabs/talos?file_name=talosctl-linux-arm64" +
		" # kpt-set: " +
		"${https://github.com/siderolabs/talos/releases/latest/download/talosctl-linux-arm64}"
	gitPin     = "GIT: 2.52.0-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}"
	vulnReason = "its v1.14.8 release reaches GO-2026-7051, which golang.org/x/net v0.64.0 fixes"
)

// TestWithPins checks that withPins swaps the CLI's pins for its new form's,
// with the reason above a source pin, keeps a comment someone wrote while the
// CLI stays built from source for a reason of its own, and leaves every other
// line as it was.
func TestWithPins(t *testing.T) {
	vulnerable := reason{text: vulnReason, vulnerable: true}

	cases := []struct {
		name     string
		env      string
		was, now tool
		why      reason
		want     string
	}{
		{
			"back to the release",
			"# Built from source: " + vulnReason + ".\n" + sourcePin + "\n" + gitPin + "\n",
			talosSource, talosRelease,
			reason{},
			releasePins + "\n" + gitPin + "\n",
		},
		{
			"to source, for a vulnerability", releasePins + "\n" + gitPin + "\n",
			talosRelease, talosSource, vulnerable,
			"# Built from source: " + vulnReason + ".\n" + sourcePin + "\n" + gitPin + "\n",
		},
		{
			"still source, for its own reason", "# Built from source: it signs with minisign.\n" +
				sourcePin + "\n", talosSource, talosSource,
			reason{text: "no prebuilt form qualifies: wolfi: no"},
			"# Built from source: it signs with minisign.\n" + sourcePin + "\n",
		},
		{
			"still source, its vulnerability gone", "# Built from source: " + vulnReason + ".\n" +
				sourcePin + "\n", talosSource, talosSource,
			reason{text: "no prebuilt form qualifies: wolfi: no"},
			"# Built from source: no prebuilt form qualifies: wolfi: no.\n" + sourcePin + "\n",
		},
	}
	for _, c := range cases {
		got, err := withPins(c.env, &c.was, &c.now, c.why)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}

		if got != c.want {
			t.Errorf("%s: withPins =\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

// TestPinnedRef checks that pinnedRef reads the tag a source pin names.
func TestPinnedRef(t *testing.T) {
	got, err := pinnedRef(&talosSource, "# A comment.\n"+sourcePin+"\n"+gitPin+"\n")
	if err != nil || got != talosRef {
		t.Errorf("pinnedRef = %q, %v, want %s", got, err, talosRef)
	}
}

// TestReachedReason checks the reason's prose, and that raise takes each
// module to its highest fix, leaving Go's standard library out.
func TestReachedReason(t *testing.T) {
	fixes := []fix{
		{"GO-2026-7038", xnet, "v0.63.0"},
		{"GO-2026-7051", xnet, xnetFix},
		{"GO-2026-7052", xnet, xnetFix},
		{"GO-2026-7100", stdlib, "v1.27.5"},
	}
	got := reachedReason(&talosRelease, installRelease, fixes)

	want := "its v1.14.8 release reaches GO-2026-7038, GO-2026-7051, GO-2026-7052 and " +
		"GO-2026-7100, which golang.org/x/net v0.64.0 and Go 1.27.5 fix"
	if got != want {
		t.Errorf("reachedReason = %q, want %q", got, want)
	}

	floors := map[string]string{}
	raise(floors, fixes)

	if want := map[string]string{xnet: xnetFix}; !maps.Equal(floors, want) {
		t.Errorf("raise = %v, want %v", floors, want)
	}
}
