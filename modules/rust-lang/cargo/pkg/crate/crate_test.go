// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package crate_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/crate"
)

// crateName is the crate the tests name.
const crateName = "taplo-cli"

func TestNameFromURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://crates.io/crates/taplo-cli":          crateName,
		"https://crates.io/crates/taplo-cli/":         crateName,
		"https://crates.io/crates/taplo-cli/versions": "",
		"https://crates.io/taplo-cli":                 "",
		"https://lib.rs/crates/taplo-cli":             "",
	} {
		got, err := crate.NameFromURL(raw)
		if want == "" {
			if err == nil {
				t.Errorf("NameFromURL(%q) = %q, want an error", raw, got)
			}

			continue
		}

		if err != nil || got != want {
			t.Errorf("NameFromURL(%q) = %q, %v, want %q", raw, got, err, want)
		}
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		crateName:               true,
		"serde_json":            true,
		"Inflector":             true,
		"1password":             false,
		"-dash":                 false,
		"with space":            false,
		"dot.ted":               false,
		"":                      false,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
	} {
		if got := crate.ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestIndexPath(t *testing.T) {
	for name, want := range map[string]string{
		"a":         "1/a",
		"ab":        "2/ab",
		"abc":       "3/a/abc",
		"taplo-cli": "ta/pl/taplo-cli",
		"Inflector": "in/fl/inflector",
	} {
		if got := crate.IndexPath(name); got != want {
			t.Errorf("IndexPath(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestDownloadURL(t *testing.T) {
	const want = "https://static.crates.io/crates/taplo-cli/taplo-cli-0.10.0.crate"
	if got := crate.DownloadURL("taplo-cli", "0.10.0"); got != want {
		t.Errorf("DownloadURL = %q, want %q", got, want)
	}
}

// IsSetter takes a crate page's bare setter, not a suffixed one or another host's.
func TestIsSetter(t *testing.T) {
	for setter, want := range map[string]bool{
		"https://crates.io/crates/taplo-cli":                   true,
		"https://crates.io/crates/taplo-cli?semver/minor":      false,
		"https://crates.io/crates/taplo-cli?name":              false,
		"https://index.crates.io/ta/pl/taplo-cli":              false,
		"https://github.com/tamasfe/taplo.git?ref/hash/string": false,
	} {
		if got := crate.IsSetter(setter); got != want {
			t.Errorf("IsSetter(%q) = %v, want %v", setter, got, want)
		}
	}
}

// A registry's download address is filled in as cargo does it, with a crate's own case where
// the address asks for it, and is the start of one when it has no part to fill in.
func TestDownloadFrom(t *testing.T) {
	const at = "https://crates.example.com/dl"

	for _, c := range []struct{ dl, name, want string }{
		{at, "Tool", at + "/Tool/1.0.0/download"},
		{at + "/{crate}-{version}.crate", "Tool", at + "/Tool-1.0.0.crate"},
		{at + "/{prefix}/{crate}", "MyTool", at + "/My/To/MyTool"},
		{at + "/{lowerprefix}/{crate}", "MyTool", at + "/my/to/MyTool"},
		{at + "/{prefix}", "Abc", at + "/3/A"},
		{at + "/{prefix}", "ab", at + "/2"},
		{at + "/{prefix}", "a", at + "/1"},
		{at + "/{sha256-checksum}", "tool", at + "/aa"},
	} {
		if got := crate.DownloadFrom(c.dl, c.name, "1.0.0", "aa"); got != c.want {
			t.Errorf("DownloadFrom(%s, %s) = %s; want %s", c.dl, c.name, got, c.want)
		}
	}
}

func TestOfCratesIO(t *testing.T) {
	for address, want := range map[string]bool{
		crate.Index: true, crate.Downloads: true, "https://Crates.io:443/api/v1/crates": true,
		"https://notcrates.io": false, "https://crates.io.example.com": false, "://": false,
	} {
		if got := crate.OfCratesIO(address); got != want {
			t.Errorf("OfCratesIO(%s) = %t; want %t", address, got, want)
		}
	}
}
