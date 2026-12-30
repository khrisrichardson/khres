// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package inventory_test

import (
	"slices"
	"strings"
	"testing"

	cdx "github.com/CycloneDX/cyclonedx-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/inventory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

const (
	envFile = "m/env.yaml"
	commit  = "55cc8345863c7cc4c66a329aec7e433d2d1c52a9"
	digest  = "3d5d3cc018e576651eeaa7e8175bce485baa96d522d17676510d3ec17b8d87b5"
	other   = "65b72ca0f4b0bf6d4ada84ec21da8851782563404ac7b8f926923d27ceced9ab"

	shellcheck = "v0.12.0@sha256:" + digest +
		" # pin: pkg:github/koalaman/shellcheck?file_name=shellcheck-*.linux.x86_64.tar.gz"
	sdk = "github.com/o/go-sdk@" + commit
)

// billOf returns the bill of materials of an env.yaml that holds lines, each a
// value and its marker, by the keys K0, K1 and on.
func billOf(t *testing.T, lines []string, modules map[string]string) (*cdx.BOM, error) {
	t.Helper()

	var contents strings.Builder
	for i, line := range lines {
		contents.WriteString("K" + string(rune('0'+i)) + ": " + line + "\n")
	}

	pins, err := marker.Read(envFile, contents.String())
	if err != nil {
		t.Fatal(err)
	}

	return inventory.BOM("w", pins, modules)
}

// Each form a value has is a component whose purl says all the value does.
func TestComponent(t *testing.T) {
	const release = "pkg:github/koalaman/shellcheck@v0.12.0?file_name="

	for name, tt := range map[string]struct {
		line, purl, version string
		kind                cdx.ComponentType
		hash                string
	}{
		"a version": {
			line: "2.56.1-r4 # pin: pkg:apk/wolfi/git", purl: "pkg:apk/wolfi/git@2.56.1-r4",
			version: "2.56.1-r4", kind: cdx.ComponentTypeApplication,
		},
		"a scoped npm package": {
			line: "1.0.0 # pin: pkg:npm/@a/b", purl: "pkg:npm/%40a/b@1.0.0",
			version: "1.0.0", kind: cdx.ComponentTypeApplication,
		},
		"a crate": {
			line: "0.10.0 # pin: pkg:cargo/taplo-cli", purl: "pkg:cargo/taplo-cli@0.10.0",
			version: "0.10.0", kind: cdx.ComponentTypeApplication,
		},
		"a Git tag": {
			line: "v1.1.0@sha1:" + commit + " # pin: pkg:github/o/r",
			purl: "pkg:github/o/r@v1.1.0?vcs_url=git%2Bhttps:%2F%2Fgithub.com%2Fo%2Fr%40" + commit,
			kind: cdx.ComponentTypeApplication, version: "v1.1.0",
		},
		"a Git tag on another host": {
			line: "v1.1.0@sha1:" + commit + " # pin: pkg:generic/r?vcs_url=git+https://git.example/o/r",
			purl: "pkg:generic/r@v1.1.0?vcs_url=git%2Bhttps:%2F%2Fgit.example%2Fo%2Fr%40" + commit,
			kind: cdx.ComponentTypeApplication, version: "v1.1.0",
		},
		"an Action": {
			line: "actions/cache/save@" + commit + " # pin: pkg:github/actions/cache",
			purl: "pkg:github/actions/cache@" + commit, version: commit,
			kind: cdx.ComponentTypeApplication,
		},
		"an image": {
			line: "ghcr.io/o/x:v2@sha256:" + digest + " # pin: pkg:oci/x?repository_url=ghcr.io/o/x",
			purl: "pkg:oci/x@sha256:" + digest + "?repository_url=ghcr.io%2Fo%2Fx&tag=v2",
			kind: cdx.ComponentTypeContainer, version: "v2",
		},
		"a file named by the tag": {
			line: shellcheck, purl: release + "shellcheck-v0.12.0.linux.x86_64.tar.gz",
			version: "v0.12.0", kind: cdx.ComponentTypeFile, hash: digest,
		},
		"a file named by the tag after its v": {
			line:    "v1.0.0@sha256:" + digest + " # pin: pkg:github/o/r?file_name=r_v*_linux.tar.gz",
			purl:    "pkg:github/o/r@v1.0.0?file_name=r_v1.0.0_linux.tar.gz",
			version: "v1.0.0", kind: cdx.ComponentTypeFile, hash: digest,
		},
		"a download": {
			line:    "0.9.9@sha256:" + digest + " # pin: pkg:generic/x.zip?download_url=https://x.dev/x.zip",
			purl:    "pkg:generic/x.zip@0.9.9?download_url=https:%2F%2Fx.dev%2Fx.zip",
			version: "0.9.9", kind: cdx.ComponentTypeFile, hash: digest,
		},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := billOf(t, []string{tt.line}, nil)
			if err != nil {
				t.Fatal(err)
			}

			c := (*b.Components)[0]
			if c.PackageURL != tt.purl || c.Version != tt.version || c.Type != tt.kind {
				t.Errorf("component = %s, version %q, type %s, want %s, %q, %s",
					c.PackageURL, c.Version, c.Type, tt.purl, tt.version, tt.kind)
			}

			hash := ""
			if c.Hashes != nil {
				hash = (*c.Hashes)[0].Value
			}

			if hash != tt.hash {
				t.Errorf("hash = %q, want %q", hash, tt.hash)
			}

			want := []cdx.EvidenceOccurrence{{Location: envFile, Symbol: "K0"}}
			if !slices.Equal(*c.Evidence.Occurrences, want) {
				t.Errorf("occurrences = %v, want %v", *c.Evidence.Occurrences, want)
			}
		})
	}
}

// A package at one version is one component, however its purl is written and
// wherever it is pinned, and at two versions is two.
func TestMerged(t *testing.T) {
	b, err := billOf(t, []string{
		"1.0.0 # pin: pkg:npm/%40a/b", "2.0.0 # pin: pkg:npm/@a/b", "1.0.0 # pin: pkg:npm/@a/b",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]int{}

	for i := range *b.Components {
		c := &(*b.Components)[i]
		got[c.PackageURL] = len(*c.Evidence.Occurrences)
	}

	if len(got) != 2 || got["pkg:npm/%40a/b@1.0.0"] != 2 || got["pkg:npm/%40a/b@2.0.0"] != 1 {
		t.Errorf("occurrences = %v, want 2 of 1.0.0 and 1 of 2.0.0", got)
	}
}

// A module dagger.toml installs is a component at its commit.
func TestInstalled(t *testing.T) {
	b, err := billOf(t, nil, map[string]string{
		"go-sdk": sdk, "deep": "github.com/o/r.git/a/b@" + commit,
	})
	if err != nil {
		t.Fatal(err)
	}

	got := make([]string, 0, len(*b.Components))

	for i := range *b.Components {
		c := &(*b.Components)[i]
		at := (*c.Evidence.Occurrences)[0]
		got = append(got, c.PackageURL+" "+at.Location+" "+at.Symbol)
	}

	want := []string{
		"pkg:github/o/go-sdk@" + commit + " dagger.toml modules.go-sdk.source",
		"pkg:github/o/r@" + commit + "#a/b dagger.toml modules.deep.source",
	}
	if !slices.Equal(got, want) {
		t.Errorf("components = %q, want %q", got, want)
	}
}

// A module with a marker is one component, by the package its marker names, and the
// marker of another file's key of that name leaves it as it is.
func TestInstalledMarked(t *testing.T) {
	const deep = "github.com/o/r/a/b@" + commit

	for file, want := range map[string]string{
		"dagger.toml":   "pkg:github/o/r@" + commit,
		"a/dagger.toml": "pkg:github/o/r@" + commit + " pkg:github/o/r@" + commit + "#a/b",
	} {
		pins, err := marker.Read(file, "[modules.deep]\nsource = \""+deep+"\" # pin: pkg:github/o/r\n")
		if err != nil {
			t.Fatal(err)
		}

		b, err := inventory.BOM("w", pins, map[string]string{"deep": deep})
		if err != nil {
			t.Fatal(err)
		}

		got := make([]string, 0, len(*b.Components))

		for i := range *b.Components {
			c := &(*b.Components)[i]
			got = append(got, c.PackageURL)

			if places := *c.Evidence.Occurrences; len(places) != 1 {
				t.Errorf("%s: %s is at %v; want one place", file, c.PackageURL, places)
			}
		}

		if strings.Join(got, " ") != want {
			t.Errorf("%s: components = %q, want %q", file, got, want)
		}
	}
}

// What the inventory could only write wrong is refused, with its place.
func TestRefused(t *testing.T) {
	for name, tt := range map[string]struct {
		lines   []string
		modules map[string]string
		want    string
	}{
		"two digests of one file": {
			lines: []string{shellcheck, strings.Replace(shellcheck, digest, other, 1)},
			want:  envFile + ": line 2: ",
		},
		"a commit of no known repository": {
			lines: []string{"v1@sha1:" + commit + " # pin: pkg:npm/x"}, want: "names no Git repository",
		},
		"an image at a commit": {
			lines: []string{"v1@sha1:" + commit + " # pin: pkg:oci/x?repository_url=ghcr.io/o/x"},
			want:  "no commit fixes",
		},
		"a module at a tag": {
			modules: map[string]string{"m": "github.com/o/r@v1.0.0"}, want: "modules.m.source",
		},
		"a module at a short commit": {
			modules: map[string]string{"m": "github.com/o/r@" + commit[:12]}, want: "full commit",
		},
		"a module of another host": {
			modules: map[string]string{"m": "example.com/o/r@" + commit}, want: "not a GitHub repository",
		},
	} {
		_, err := billOf(t, tt.lines, tt.modules)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want one that says %q", name, err, tt.want)
		}
	}
}

// The order the pins are read in does not change a byte, and neither does the
// line each is on.
func TestMarshalStable(t *testing.T) {
	pins, err := marker.Read(envFile, "A: 1.0.0 # pin: pkg:npm/b\nB: "+shellcheck+
		"\nC: 1.0.0 # pin: pkg:npm/b\nD: v2@sha256:"+digest+
		" # pin: pkg:oci/x?repository_url=ghcr.io/o/x\n")
	if err != nil {
		t.Fatal(err)
	}

	write := func() string {
		b, err := inventory.BOM("w", pins, map[string]string{"go-sdk": sdk})
		if err != nil {
			t.Fatal(err)
		}

		out, err := inventory.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}

		return out
	}

	before := write()

	slices.Reverse(pins)

	for i := range pins {
		pins[i].Line += 7
	}

	if after := write(); after != before {
		t.Errorf("the same pins give\n%s\nand\n%s", before, after)
	}

	for _, absent := range []string{"serialNumber", "timestamp", `\u0026`} {
		if strings.Contains(before, absent) {
			t.Errorf("the bill of materials holds %s:\n%s", absent, before)
		}
	}
}
