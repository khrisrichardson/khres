// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	gitPin      = "GIT: 2.52.0-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=git}"
	noneQualify = "no prebuilt form qualifies: wolfi: no"
	releaseNo   = "release: no"
	vulnReason  = "its v1.14.8 release reaches GO-2026-7051, which golang.org/x/net v0.64.0 fixes"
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
			reason{text: noneQualify},
			"# Built from source: it signs with minisign.\n" + sourcePin + "\n",
		},
		{
			"still source, its vulnerability gone", "# Built from source: " + vulnReason + ".\n" +
				sourcePin + "\n", talosSource, talosSource,
			reason{text: noneQualify},
			"# Built from source: no prebuilt form qualifies: wolfi: no.\n" + sourcePin + "\n",
		},
		{
			"still source, its floors kept", "# Built from source: " + vulnReason + ".\n" +
				sourcePin + "\n", talosSource, talosSource,
			reason{text: noneQualify, kept: true},
			"# Built from source: " + vulnReason + ".\n" + sourcePin + "\n",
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

// TestReadPin checks that readPin reads the tag a source pin names, and of a
// Wolfi pin its version and the release it ships.
func TestReadPin(t *testing.T) {
	source := talosSource
	source.Ref = ""

	err := readPin(&source, "# A comment.\n"+sourcePin+"\n"+gitPin+"\n")
	if err != nil || source.Ref != talosRef {
		t.Errorf("readPin = %q, %v, want %s", source.Ref, err, talosRef)
	}

	wolfi := tool{Install: installWolfi, Apk: "git"}

	err = readPin(&wolfi, gitPin+"\n")
	if err != nil || wolfi.Ref != "v2.52.0" || wolfi.ApkVersion != "2.52.0-r0" {
		t.Errorf("readPin = %q at %q, %v", wolfi.Ref, wolfi.ApkVersion, err)
	}

	if err = readPin(&source, gitPin+"\n"); err == nil {
		t.Error("readPin found a pin env.yaml does not hold")
	}
}

// TestRechoose checks which form a module built from source takes next, and
// that it loses a floor only to a prebuilt form or to a build that needs it no
// more, never because no prebuilt binary could be scanned.
func TestRechoose(t *testing.T) {
	const xsys, xsysFix = "golang.org/x/sys", "v0.40.0"

	no := func(context.Context, *tool) error { return unqualified("no") }
	yes := func(context.Context, *tool) error { return nil }
	netFix := []fix{{"GO-2026-7051", xnet, xnetFix}}
	older := map[string]string{xnet: "v0.62.0", xsys: "v0.39.0"}

	cases := []struct {
		name    string
		was     map[string]string // the floors before
		release func(context.Context, *tool) error
		fixes   []fix
		selects map[string]string
		install string
		floors  map[string]string
		kept    bool   // the comment above the pin still holds
		why     string // part of the reason
	}{
		{
			"nothing to scan keeps the floor",
			map[string]string{xnet: xnetFix},
			no, nil, older,
			installSource,
			map[string]string{xnet: xnetFix},
			true, releaseNo,
		},
		{
			"nothing to scan and no floor", nil, no, nil, nil,
			installSource, nil, false, releaseNo,
		},
		{
			"the build meets the floor",
			map[string]string{xnet: xnetFix},
			no, nil,
			map[string]string{xnet: xnetFix},
			installSource, nil, false, releaseNo,
		},
		{
			"the build is past the floor",
			map[string]string{xnet: xnetFix},
			no, nil,
			map[string]string{xnet: "v0.70.0"},
			installSource, nil, false, releaseNo,
		},
		{
			"the build uses no such module",
			map[string]string{xnet: xnetFix},
			no, nil,
			map[string]string{xsys: xsysFix},
			installSource, nil, false, releaseNo,
		},
		{
			"a scan finds the same",
			map[string]string{xnet: xnetFix},
			yes, netFix, older,
			installSource,
			map[string]string{xnet: xnetFix},
			false, "reaches GO-2026-7051",
		},
		{
			"a scan finds another",
			map[string]string{xsys: xsysFix},
			yes, netFix, older,
			installSource,
			map[string]string{xnet: xnetFix, xsys: xsysFix},
			false,
			"an earlier scan raised golang.org/x/sys to v0.40.0",
		},
		{
			"a scan finds a lower fix",
			map[string]string{xnet: "v0.65.0"},
			yes, netFix, older,
			installSource,
			map[string]string{xnet: "v0.65.0"},
			false, "reaches GO-2026-7051",
		},
		{
			"a scan finds nothing",
			map[string]string{xnet: xnetFix},
			yes, nil, older,
			installRelease, nil, false, "",
		},
	}
	for _, c := range cases {
		was := talosSource
		was.Floors = c.was

		got, why, err := rechoose(context.Background(), &was, "cmd/talosctl", forms{
			qualify: map[string]func(context.Context, *tool) error{
				installWolfi: no, installRelease: c.release,
			},
			fixes: func(context.Context, *tool, string) ([]fix, error) { return c.fixes, nil },
			selects: func(context.Context, *tool) (map[string]string, error) {
				return c.selects, nil
			},
		})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}

		if got.Install != c.install || !maps.Equal(got.Floors, c.floors) {
			t.Errorf("%s: %s with floors %v, want %s with %v",
				c.name, got.Install, got.Floors, c.install, c.floors)
		}

		if !strings.Contains(why.text, c.why) || why.kept != c.kept {
			t.Errorf("%s: why = %+v", c.name, why)
		}
	}
}

// TestRechooseFails checks that a build whose modules cannot be listed fails the
// run rather than dropping the floors it would be held against.
func TestRechooseFails(t *testing.T) {
	was := talosSource
	was.Floors = map[string]string{xnet: xnetFix}
	no := func(context.Context, *tool) error { return unqualified("no") }
	broken := errors.New("no network")

	_, _, err := rechoose(context.Background(), &was, "cmd/talosctl", forms{
		qualify: map[string]func(context.Context, *tool) error{installWolfi: no, installRelease: no},
		selects: func(context.Context, *tool) (map[string]string, error) { return nil, broken },
	})
	if !errors.Is(err, broken) {
		t.Errorf("rechoose = %v, want %v", err, broken)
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

// TestSelected checks that listModules finds a module only a dependency
// requires, whose version a floor may have to raise, with a go.mod that lists it
// and with those too old to: before go 1.17, or naming no version.
func TestSelected(t *testing.T) {
	const deep, deepVersion = "example.com/deep", "v0.62.0"

	replaced := "require example.com/direct v1.0.0\n" +
		"replace example.com/direct => ./direct\nreplace " + deep + " => ./deep\n"

	for name, mod := range map[string]string{
		"go 1.16":         "go 1.16\n",
		"no go directive": "",
		"go 1.17":         "go 1.17\nrequire " + deep + " " + deepVersion + " // indirect\n",
	} {
		dir := t.TempDir()

		for file, contents := range map[string]string{
			goModFile:             "module example.com/main\n" + mod + replaced,
			"direct/" + goModFile: "module example.com/direct\nrequire " + deep + " " + deepVersion + "\n",
			"deep/" + goModFile:   "module " + deep + "\n",
		} {
			at := filepath.Join(dir, file)
			if err := os.MkdirAll(filepath.Dir(at), 0o750); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(at, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		cmd := exec.CommandContext(t.Context(), listModules[0], listModules[1:]...)
		cmd.Dir = dir

		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOPROXY=off")

		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		want := map[string]string{"example.com/direct": "v1.0.0", deep: deepVersion}
		if got := selected(string(out)); !maps.Equal(got, want) {
			t.Errorf("%s: selected = %v, want %v", name, got, want)
		}
	}
}
