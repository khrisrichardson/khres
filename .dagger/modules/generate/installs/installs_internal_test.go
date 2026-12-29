// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package installs

import (
	"context"
	"errors"
	"fmt"
	"go/format"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/generate/tools"
)

const (
	talosRepo   = "https://github.com/siderolabs/talos"
	talosCommit = "e3d06c54ff647f9d532478881b710e6d02f25853"
	talosRef    = "v1.14.8"
	xnet        = "golang.org/x/net"
	xnetFix     = "v0.64.0"
	otherID     = "GO-2026-1"
	xnetID      = "GO-2026-7051"
	xnetHalfway = "v0.63.0"
	xnetOld     = "v0.60.0"
)

// talosSource and talosRelease are talosctl built from source and installed
// from its release assets.
var (
	talosSource = tools.Tool{
		Install: record.InstallSource, Repo: talosRepo, Ref: talosRef, Commit: talosCommit,
		Bin: "talosctl",
	}
	talosRelease = tools.Tool{
		Install: record.InstallRelease, Repo: talosRepo, Ref: talosRef, Bin: "talosctl",
		Release: "siderolabs/talos", Assets: []tools.Asset{
			{Value: talosRef + "@" + amd64Digest, Name: "talosctl-linux-amd64"},
			{Value: talosRef + "@" + arm64Digest, Name: "talosctl-linux-arm64"},
			{Value: talosRef + "@" + darwinDigest, Name: "talosctl-darwin-arm64"},
		},
	}
)

// The digests of the assets talosRelease pins.
var (
	amd64Digest  = "sha256:" + strings.Repeat("a", 64)
	arm64Digest  = "sha256:" + strings.Repeat("b", 64)
	darwinDigest = "sha256:" + strings.Repeat("c", 64)
)

// The pins of talosctl in each form, and of a package it runs with, as gofmt aligns them
// in one group.
var (
	sourcePins = "\ttalosctlPin = \"" + talosRef + "@sha1:" + talosCommit +
		"\" // pin: pkg:github/siderolabs/talos\n"
	releasePins = releasePin("talosctlLinuxAmd64Pin ", amd64Digest, "talosctl-linux-amd64") +
		releasePin("talosctlLinuxArm64Pin ", arm64Digest, "talosctl-linux-arm64") +
		releasePin("talosctlDarwinArm64Pin", darwinDigest, "talosctl-darwin-arm64")
)

// releasePin returns the line that pins file, an asset of talosctl's release, at digest.
func releasePin(name, digest, file string) string {
	return "\t" + name + " = \"" + talosRef + "@" + digest +
		"\" // pin: pkg:github/siderolabs/talos?file_name=" + file + "\n"
}

// pinnedGo returns the pinned.go that holds lines, as gofmt formats it.
func pinnedGo(t *testing.T, lines ...string) string {
	t.Helper()

	src, err := format.Source([]byte("package main\n\nconst (\n" + strings.Join(lines, "") + ")\n"))
	if err != nil {
		t.Fatal(err)
	}

	return string(src)
}

const (
	gitPins = "\t// git, to read a history.\n" +
		"\tgitPin = \"2.52.0-r0\" // pin: pkg:apk/wolfi/git\n"
	// vulnComment is vulnReason as withPins wraps it above a pin.
	vulnComment = "\t// Built from source: its v1.14.8 release reaches GO-2026-7051, which\n" +
		"\t// golang.org/x/net v0.64.0 fixes.\n"
	minisign    = "\t// Built from source: it signs with minisign.\n"
	noneQualify = "no prebuilt form qualifies: wolfi: no"
	vulnReason  = "its v1.14.8 release reaches GO-2026-7051, which golang.org/x/net v0.64.0 fixes"
)

// errNo says that a form does not qualify.
var errNo = fmt.Errorf("%w: no", ErrUnqualified)

// TestEdits checks what a whole run writes: a module whose release turns out to be
// vulnerable gets a source form with floors and a source pin that says why, while
// one whose release stays clean is left as it is.
func TestEdits(t *testing.T) {
	const (
		dir    = "modules/siderolabs/talos/cmd/talosctl/"
		head   = "cli:\n  repo: github.com/siderolabs/talos\n  pkg: cmd/talosctl\n"
		cobra  = "framework:\n  cobra:\n    depth: 3\n"
		module = "."
	)

	files := tree.Files{
		dir + record.File:      head + cobra + "install:\n  release: {}\n",
		dir + khrespins.GoFile: pinnedGo(t, releasePins, gitPins),
	}

	for _, reaches := range []bool{false, true} {
		asked := 0
		forms := &Forms{
			Qualify: map[string]func(context.Context, *tools.Tool) error{
				record.InstallWolfi:   func(context.Context, *tools.Tool) error { return errNo },
				record.InstallRelease: func(context.Context, *tools.Tool) error { return nil },
			},
			Fixes: func(_ context.Context, tool *tools.Tool, _ string) ([]Fix, error) {
				if !reaches || len(tool.Floors) > 0 {
					return nil, nil
				}

				return []Fix{{xnetID, xnet, xnetFix}}, nil
			},
			Source: func(_ context.Context, tool *tools.Tool, pkg string) error {
				tool.Commit, tool.Module, tool.Pkg = talosCommit, module, "./"+pkg

				return nil
			},
		}

		edits, err := Edits(t.Context(), files, tools.SDK{}, func(was *tools.Tool) *Forms {
			asked++

			if was.Ref != talosRef {
				t.Errorf("asked of the release %q, want %s", was.Ref, talosRef)
			}

			return forms
		}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}

		if asked != 1 {
			t.Errorf("asked of %d tools, want 1", asked)
		}

		if !reaches {
			if len(edits) != 0 {
				t.Errorf("a clean release gave the edits %v, want none", edits)
			}

			continue
		}

		vulnerableEdits(t, edits, dir)
	}
}

// vulnerableEdits checks that edits make the module at dir, whose release reaches a
// vulnerability, build from source, with its floor and the reason.
func vulnerableEdits(t *testing.T, edits tree.Edits, dir string) {
	t.Helper()

	if len(edits) != 2 || edits[0].Path != dir+record.File || edits[1].Path != dir+khrespins.GoFile {
		t.Fatalf("a vulnerable release gave the edits %v, want its record and its pins", edits)
	}

	r, err := record.Parse(edits[0].Contents)
	if err != nil {
		t.Fatal(err)
	}

	if r.Install.Source == nil || r.Install.Source.Floors[xnet] != xnetFix {
		t.Errorf("the record is now\n%s\nwant a build from source with %s at %s",
			edits[0].Contents, xnet, xnetFix)
	}

	want := pinnedGo(t, vulnComment, sourcePins, gitPins)
	if edits[1].Contents != want {
		t.Errorf("the pins are now\n%s\nwant\n%s", edits[1].Contents, want)
	}
}

// TestWithPins checks that withPins swaps the CLI's pins for its new form's,
// with the reason above a source pin, keeps a comment someone wrote while the
// CLI stays built from source for a reason of its own, and leaves every other
// line as it was.
func TestWithPins(t *testing.T) {
	vulnerable := reason{text: vulnReason, vulnerable: true}

	cases := []struct {
		name     string
		pinned   string
		was, now tools.Tool
		why      reason
		want     string
	}{
		{
			"back to the release", pinnedGo(t, vulnComment, sourcePins, gitPins),
			talosSource, talosRelease,
			reason{},
			pinnedGo(t, releasePins, gitPins),
		},
		{
			"to source, for a vulnerability", pinnedGo(t, releasePins, gitPins),
			talosRelease, talosSource, vulnerable,
			pinnedGo(t, vulnComment, sourcePins, gitPins),
		},
		{
			"after another package", pinnedGo(t, gitPins, releasePins),
			talosRelease, talosSource, vulnerable,
			pinnedGo(t, gitPins, vulnComment, sourcePins),
		},
		{
			"still source, for its own reason", pinnedGo(t, minisign, sourcePins),
			talosSource, talosSource,
			reason{text: noneQualify},
			pinnedGo(t, minisign, sourcePins),
		},
		{
			"still source, now for a vulnerability", pinnedGo(t, minisign, sourcePins),
			talosSource, talosSource, vulnerable,
			pinnedGo(t, vulnComment, sourcePins),
		},
		{
			"still source, with no reason written", pinnedGo(t, sourcePins),
			talosSource, talosSource,
			reason{text: noneQualify},
			pinnedGo(t, "\t// Built from source: no prebuilt form qualifies: wolfi: no.\n", sourcePins),
		},
		{
			"still source, its vulnerability gone", pinnedGo(t, vulnComment, sourcePins),
			talosSource, talosSource,
			reason{text: noneQualify},
			pinnedGo(t, "\t// Built from source: no prebuilt form qualifies: wolfi: no.\n", sourcePins),
		},
		{
			"still source, its vulnerability named across lines",
			pinnedGo(t, "\t// Built from source: its v1.14.8 release reaches\n\t// GO-2026-7051.\n",
				sourcePins),
			talosSource, talosSource,
			reason{text: noneQualify},
			pinnedGo(t, "\t// Built from source: no prebuilt form qualifies: wolfi: no.\n", sourcePins),
		},
	}
	for _, c := range cases {
		got, err := withPins(c.pinned, &c.was, &c.now, c.why)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}

		if got != c.want {
			t.Errorf("%s: withPins =\n%s\nwant\n%s", c.name, got, c.want)
		}
	}

	// A line between them would be lost.
	apart := strings.Replace(pinnedGo(t, releasePins), "\ttalosctlLinuxArm64Pin",
		"\n\ttalosctlLinuxArm64Pin", 1)
	if got, err := withPins(apart, &talosRelease, &talosSource, vulnerable); err == nil {
		t.Errorf("withPins of pins apart from each other = %s, want an error", got)
	}
}

// TestReadPin checks that readPin reads the tag and commit a source pin names, and of a
// Wolfi pin its version and the release it ships.
func TestReadPin(t *testing.T) {
	source := talosSource
	source.Ref, source.Commit = "", ""

	err := readPin(&source, pinnedGo(t, minisign, sourcePins, gitPins))
	if err != nil || source.Ref != talosRef || source.Commit != talosCommit {
		t.Errorf("readPin = %q at %q, %v, want %s at %s",
			source.Ref, source.Commit, err, talosRef, talosCommit)
	}

	wolfi := tools.Tool{Install: record.InstallWolfi, Apk: "git"}

	err = readPin(&wolfi, pinnedGo(t, gitPins))
	if err != nil || wolfi.Ref != "v2.52.0" || wolfi.ApkVersion != "2.52.0-r0" {
		t.Errorf("readPin = %q at %q, %v", wolfi.Ref, wolfi.ApkVersion, err)
	}

	if err = readPin(&source, pinnedGo(t, gitPins)); err == nil {
		t.Error("readPin found a pin pinned.go does not hold")
	}
}

// TestRechoose checks which form a module takes next, from what each prebuilt
// binary and the build from source reach, and why.
func TestRechoose(t *testing.T) {
	no := func(context.Context, *tools.Tool) error { return errNo }
	yes := func(context.Context, *tools.Tool) error { return nil }
	netFix := []Fix{{xnetID, xnet, xnetFix}}

	cases := []struct {
		name    string
		release func(context.Context, *tools.Tool) error
		reaches []Fix // what a binary with no floor reaches
		install string
		floors  map[string]string
		why     reason
	}{
		{
			"nothing qualifies", no, netFix, record.InstallSource,
			map[string]string{xnet: xnetFix},
			reason{text: "no prebuilt form qualifies: wolfi: no; release: no"},
		},
		{
			"the release is vulnerable", yes, netFix, record.InstallSource,
			map[string]string{xnet: xnetFix},
			reason{text: vulnReason, vulnerable: true},
		},
		{"the release is clean", yes, nil, record.InstallRelease, nil, reason{}},
	}
	for _, c := range cases {
		was := talosSource
		was.Floors = map[string]string{xnet: "v0.1.0"}

		got, why, err := rechoose(t.Context(), &was, "cmd/talosctl", &Forms{
			Qualify: map[string]func(context.Context, *tools.Tool) error{
				record.InstallWolfi: no, record.InstallRelease: c.release,
			},
			Fixes: func(_ context.Context, t *tools.Tool, form string) ([]Fix, error) {
				if len(t.Floors) > 0 {
					return nil, nil
				}

				if form == record.InstallRelease && len(c.reaches) > 0 {
					// Stripped, it seems to reach what the source does not.
					return append(slices.Clone(c.reaches), Fix{"GO-2026-7052", xnet, xnetFix}), nil
				}

				return c.reaches, nil
			},
		})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}

		if got.Install != c.install || !maps.Equal(got.Floors, c.floors) || why != c.why {
			t.Errorf("%s: %s with floors %v, since %+v, want %s with %v, since %+v",
				c.name, got.Install, got.Floors, why, c.install, c.floors, c.why)
		}
	}
}

// TestSourceFloors checks that a build from source gets the floors its own
// binary needs, whatever floors it had and whether its form was chosen or asked
// for by name, and that a named form keeps its pins.
func TestSourceFloors(t *testing.T) {
	known := []Fix{
		{"GO-2026-7038", xnet, xnetHalfway},
		{xnetID, xnet, xnetFix},
		{"GO-2026-7100", stdlib, "v99.0.0"},
	}

	cases := []struct {
		name  string
		was   map[string]string
		built string // the x/net the build uses with no floor
		want  map[string]string
	}{
		{"needs none", nil, xnetFix, nil},
		{"gets one", nil, xnetOld, map[string]string{xnet: xnetFix}},
		{
			"keeps one", map[string]string{xnet: xnetFix}, xnetOld, map[string]string{xnet: xnetFix},
		},
		{
			"has one too low",
			map[string]string{xnet: xnetHalfway},
			xnetOld,
			map[string]string{xnet: xnetFix},
		},
		{"has one it is past", map[string]string{xnet: xnetFix}, "v0.70.0", nil},
	}
	for _, c := range cases {
		no := func(context.Context, *tools.Tool) error { return errNo }
		f := &Forms{
			Qualify: map[string]func(context.Context, *tools.Tool) error{
				record.InstallWolfi: no, record.InstallRelease: no,
			},
			Fixes: func(_ context.Context, t *tools.Tool, _ string) ([]Fix, error) {
				versions := map[string]string{xnet: c.built, stdlib: "v1.27.5"}
				maps.Copy(versions, t.Floors)

				var reached []Fix

				for _, k := range known {
					if semver.Compare(versions[k.Module], k.Version) < 0 {
						reached = append(reached, k)
					}
				}

				return reached, nil
			},
		}

		for _, named := range []bool{false, true} {
			was, pins := talosSource, pinnedGo(t, minisign, sourcePins)
			was.Floors = c.was
			r := record.Record{Install: record.Install{Named: named, Source: &record.SourceInstall{}}}

			if named {
				// Asked for by name, it stays, though the release qualifies.
				f.Qualify[record.InstallRelease] = func(context.Context, *tools.Tool) error { return nil }
			}

			now, nowPins, err := installedNow(t.Context(), &r, &was, pins, f)
			if err != nil || nowPins != pins || now.Install != record.InstallSource {
				t.Fatalf("%s, named %v: %v, and pinned.go\n%s", c.name, named, err, nowPins)
			}

			if !maps.Equal(now.Floors, c.want) || (now.Floors == nil) != (c.want == nil) {
				t.Errorf("%s, named %v: floors = %v, want %v", c.name, named, now.Floors, c.want)
			}
		}
	}
}

// TestRaiseSource checks that the scans follow a floor that brings in a module
// with a vulnerability of its own, and give up on floors that never settle.
func TestRaiseSource(t *testing.T) {
	const brought = "example.com/brought"

	follows := func(_ context.Context, t *tools.Tool, _ string) ([]Fix, error) {
		switch {
		case t.Floors[xnet] == "":
			return []Fix{{xnetID, xnet, xnetFix}}, nil
		case t.Floors[brought] == "":
			return []Fix{{otherID, brought, "v1.2.0"}}, nil
		}

		return nil, nil
	}

	c := talosSource

	unraised, err := raiseSource(t.Context(), &c, &Forms{Fixes: follows})
	if want := map[string]string{xnet: xnetFix, brought: "v1.2.0"}; err != nil ||
		!maps.Equal(c.Floors, want) {
		t.Errorf("raiseSource = %v, %v, want %v", c.Floors, err, want)
	}

	if len(unraised) != 1 || unraised[0].ID != xnetID {
		t.Errorf("raiseSource found %v with no floor, want %s", unraised, xnetID)
	}

	scanned := 0
	never := func(context.Context, *tools.Tool, string) ([]Fix, error) {
		scanned++

		return []Fix{{otherID, brought, fmt.Sprintf("v1.%d.0", scanned)}}, nil
	}

	_, err = raiseSource(t.Context(), &c, &Forms{Fixes: never})
	if err == nil || scanned != sourceScans {
		t.Errorf("raiseSource = %v after %d scans, want an error after %d", err, scanned, sourceScans)
	}

	broken := errors.New("no network")
	fails := func(context.Context, *tools.Tool, string) ([]Fix, error) { return nil, broken }

	_, err = raiseSource(t.Context(), &c, &Forms{Fixes: fails})
	if !errors.Is(err, broken) {
		t.Errorf("raiseSource = %v, want %v", err, broken)
	}
}

// TestScanFails checks that a scan of the build from source that cannot run
// leaves nothing to write, whether the module's form was chosen or asked for by
// name: no floors, which would drop those it has, and no pins.
func TestScanFails(t *testing.T) {
	broken := errors.New("no network")
	no := func(context.Context, *tools.Tool) error { return errNo }
	f := &Forms{
		Qualify: map[string]func(context.Context, *tools.Tool) error{
			record.InstallWolfi: no, record.InstallRelease: no,
		},
		Fixes: func(context.Context, *tools.Tool, string) ([]Fix, error) { return nil, broken },
	}

	for _, named := range []bool{false, true} {
		was := talosSource
		was.Floors = map[string]string{xnet: xnetFix}
		r := record.Record{Install: record.Install{Named: named, Source: &record.SourceInstall{}}}

		now, pins, err := installedNow(t.Context(), &r, &was, pinnedGo(t, sourcePins), f)
		if !errors.Is(err, broken) || now != nil || pins != "" {
			t.Errorf("named %v: installedNow = %v, %q, %v, want nothing and %v",
				named, now, pins, err, broken)
		}
	}
}

// TestElsewhere checks that a module of a Wolfi package gets a build for other hosts at
// the commit the package was built from, whether its form was chosen or asked for by
// name, that a later package moves it, and that it is left as it was, with an error that
// names both commits, when a tag or the package names another.
func TestElsewhere(t *testing.T) {
	const (
		file    = "modules/example/widget/cmd/widget/" + record.File
		other   = "b885999ed48e497e2d8992e9bb89a3b69eedf687"
		version = "example.com/widget.version"
		head    = "cli:\n  repo: github.com/example/widget\n  pkg: cmd/widget\n" +
			"framework:\n  flag: {}\ninstall:\n  wolfi:\n    apk: widget\n    binPath: /usr/bin/widget\n"
		filled = head + "    elsewhere:\n      ref: v2.0.0\n      commit: " + talosCommit +
			"\n      module: .\n      main: ./cmd/widget\n      variables:\n        " + version +
			": 2.0.0\n      floors:\n        " + xnet + ": " + xnetFix + "\n"
	)

	earlier := strings.NewReplacer("v2.0.0", "v1.0.0", talosCommit, other, "2.0.0", "1.0.0").
		Replace(filled)

	for name, tc := range map[string]struct {
		recorded, built, tagged string
		want                    string
	}{
		"not written yet":       {head, talosCommit, talosCommit, filled},
		"as recorded":           {filled, talosCommit, talosCommit, ""},
		"the package moved":     {earlier, talosCommit, talosCommit, filled},
		"the tag moved":         {filled, other, other, ""},
		"the tag alone moved":   {filled, talosCommit, other, ""},
		"another commit packed": {head, other, talosCommit, ""},
	} {
		for _, named := range []string{"", "  named: true\n"} {
			files := tree.Files{
				file: tc.recorded + named,
				strings.Replace(file, record.File, khrespins.GoFile, 1): pinnedGo(t,
					"\twidgetPin = \"2.0.0-r3\" // pin: pkg:apk/wolfi/widget\n"),
			}

			edits, err := Edits(t.Context(), files, tools.SDK{}, func(*tools.Tool) *Forms {
				return &Forms{
					Qualify: map[string]func(context.Context, *tools.Tool) error{
						record.InstallWolfi: func(context.Context, *tools.Tool) error { return nil },
					},
					Fixes: func(_ context.Context, t *tools.Tool, form string) ([]Fix, error) {
						if form == record.InstallWolfi || len(t.Floors) > 0 {
							return nil, nil
						}

						return []Fix{{xnetID, xnet, xnetFix}}, nil
					},
					Built: func(_ context.Context, _ *tools.Tool, pkg string) (*Built, error) {
						return &Built{
							Commit: tc.built, Tagged: tc.tagged, Module: ".", Main: "./" + pkg,
							Variables: map[string]string{version: "2.0.0", "main.state": "dirty"},
						}, nil
					},
				}
			}, io.Discard)

			if tc.built != tc.tagged || strings.HasPrefix(name, "the tag") {
				refused(t, name, edits, err, talosCommit, other)

				continue
			}

			var got string
			if len(edits) > 0 {
				got = edits[0].Contents
			}

			want := tc.want
			if want != "" {
				want = record.Header + want + named
			}

			if err != nil || got != want {
				t.Errorf("%s%s: the record is now\n%s\n%v; want\n%s", name, named, got, err, want)
			}
		}
	}
}

// refused checks that a run that found another commit gave no edit, and an error that
// names both commits, and the record where the tag is what moved.
func refused(t *testing.T, name string, edits tree.Edits, err error, commits ...string) {
	t.Helper()

	if len(edits) != 0 || !errors.Is(err, ErrCommit) {
		t.Fatalf("%s: %v, %v; want no edit and %v", name, edits, err, ErrCommit)
	}

	for _, commit := range commits {
		if !strings.Contains(err.Error(), commit) {
			t.Errorf("%s: %v does not name %s", name, err, commit)
		}
	}

	moved := strings.HasPrefix(name, "the tag")
	if strings.Contains(err.Error(), record.File+" records") != moved {
		t.Errorf("%s: %v names the record = %t, want %t", name, err, !moved, moved)
	}
}

// TestIdentity checks that what a package's build set is kept when it says what was
// built, and not what is true of that build alone, and that a build that records the
// release neither in a variable nor as its version is an error.
func TestIdentity(t *testing.T) {
	kept := map[string]string{
		"a.Bare": "1.2.3", "a.Tag": "v1.2.3", "a.Commit": talosCommit, "a.Short": talosCommit[:7],
		"a.Date": "2026-12-17T21:01:06Z",
	}

	given := map[string]string{
		"a.Platform": "linux/amd64", "a.Path": "/home/build/a-1.2.3", "a.State": "dirty",
		"a.Few": talosCommit[:3], "a.Empty": "", "a.Later": "1.2.30",
	}
	maps.Copy(given, kept)

	got, err := identity(&Built{Commit: talosCommit, Variables: given}, "v1.2.3")
	if err != nil || !maps.Equal(got, kept) {
		t.Errorf("identity = %q, %v; want %q", got, err, kept)
	}

	for version, recorded := range map[string]bool{
		"v1.2.3": true, "v1.2.3+dirty": true, "v1.2.30": false, "(devel)": false, "": false,
	} {
		got, err := identity(&Built{
			Commit: talosCommit, Version: version,
			Variables: map[string]string{"a.Commit": talosCommit, "a.Version": "1.2.2"},
		}, "v1.2.3")
		if recorded && (err != nil || len(got) != 1) || !recorded && !errors.Is(err, ErrVersion) {
			t.Errorf("identity of a binary of %q = %q, %v; want it to pass = %t",
				version, got, err, recorded)
		}
	}
}

// TestConfirmed checks that a reason names what the build from source reaches
// too, of what a prebuilt binary seems to, and all of it when it reaches none.
func TestConfirmed(t *testing.T) {
	reached, only := Fix{xnetID, xnet, xnetFix}, Fix{"GO-2026-7052", xnet, xnetFix}
	other := Fix{otherID, "example.com/other", "v1.0.0"}

	for _, c := range []struct{ unraised, want []Fix }{
		{[]Fix{other, reached}, []Fix{reached}},
		{nil, []Fix{reached, only}},
		{[]Fix{other}, []Fix{reached, only}},
	} {
		if got := confirmed([]Fix{reached, only}, c.unraised); !slices.Equal(got, c.want) {
			t.Errorf("confirmed with %v = %v, want %v", c.unraised, got, c.want)
		}
	}
}

// TestRequires checks that a build keeps what its record requires of a Go
// module, through the scans, until the pinned source requires that or later
// itself, which is said, and that a later floor wins over it.
func TestRequires(t *testing.T) {
	const pastFix = "v0.70.0"

	fixed := map[string]string{xnet: xnetFix}

	for name, c := range map[string]struct {
		source string            // what the pinned source requires
		still  bool              // whether the record's entry stays
		floors map[string]string // what a vulnerability needs, if any
		raised string            // what the build raises the module to
	}{
		"source below":       {"v0.17.0", true, nil, xnetHalfway},
		"source without it":  {"", true, nil, xnetHalfway},
		"source reaches it":  {xnetHalfway, false, nil, ""},
		"source is past it":  {pastFix, false, nil, ""},
		"vulnerable at that": {"v0.17.0", true, fixed, xnetFix},
	} {
		f := &Forms{
			Fixes: func(_ context.Context, t *tools.Tool, _ string) ([]Fix, error) {
				if c.floors == nil || semver.Compare(t.Raised()[xnet], xnetFix) >= 0 {
					return nil, nil
				}

				return []Fix{{xnetID, xnet, xnetFix}}, nil
			},
			Required: func(context.Context, *tools.Tool) (map[string]string, error) {
				return map[string]string{xnet: c.source}, nil
			},
		}

		was := talosSource
		was.Requires = map[string]string{xnet: xnetHalfway}
		now := was

		if _, err := raiseSource(t.Context(), &now, f); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if _, ok := now.Requires[xnet]; ok != c.still {
			t.Errorf("%s: requires = %v, want it kept: %v", name, now.Requires, c.still)
		}

		if !maps.Equal(now.Floors, c.floors) || now.Raised()[xnet] != c.raised {
			t.Errorf("%s: floors = %v and raised = %v, want %v and %s",
				name, now.Floors, now.Raised(), c.floors, c.raised)
		}

		said := caughtUp("tool.yaml", &was, &now)
		if (said == "") != c.still || !c.still && !strings.Contains(said, xnet+" "+xnetHalfway) {
			t.Errorf("%s: Installs says %q", name, said)
		}
	}

	broken := errors.New("no network")
	b := talosSource
	b.Requires = fixed

	_, err := raiseSource(t.Context(), &b, &Forms{
		Required: func(context.Context, *tools.Tool) (map[string]string, error) { return nil, broken },
	})
	if !errors.Is(err, broken) {
		t.Errorf("raiseSource = %v, want %v", err, broken)
	}
}

// TestPinnedRepository checks what the pin of each install form names of the
// repository Framework reads: a build from source a commit, and a release asset
// and a Wolfi package only the release's tag, so pinnedTree checks that out.
func TestPinnedRepository(t *testing.T) {
	const cli = "cli:\n  repo: github.com/siderolabs/talos\n  pkg: cmd/talosctl\n" +
		"framework:\n  cobra:\n    depth: 3\n"

	for name, tc := range map[string]struct {
		record, pins, commit string
	}{
		record.InstallSource: {
			cli + "install:\n  source:\n    module: .\n    main: ./cmd/talosctl\n",
			pinnedGo(t, sourcePins, gitPins), talosCommit,
		},
		record.InstallRelease: {cli + "install:\n  release: {}\n", pinnedGo(t, releasePins), ""},
		record.InstallWolfi: {
			cli + "install:\n  wolfi:\n    apk: talosctl\n    binPath: /usr/bin/talosctl\n",
			pinnedGo(t, gitPins, "\tt = \"1.14.8-r2\" // pin: pkg:apk/wolfi/talosctl\n"), "",
		},
	} {
		r, err := record.Parse(tc.record)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		tool, err := tools.FromRecord(r, "modules/siderolabs/talos", tools.SDK{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		err = readPin(tool, tc.pins)
		if err != nil || tool.Repo != talosRepo || tool.Ref != talosRef ||
			tool.Commit != tc.commit {
			t.Errorf("%s: pinned %s at %q, commit %q, %v; want %s, commit %q", name,
				tool.Repo, tool.Ref, tool.Commit, err, talosRef, tc.commit)
		}
	}
}
