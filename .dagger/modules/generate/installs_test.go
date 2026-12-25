// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/semver"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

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
		Install: installSource, Repo: talosRepo, Ref: talosRef, Commit: talosCommit, Bin: "talosctl",
	}
	talosRelease = tools.Tool{
		Install: installRelease, Repo: talosRepo, Ref: talosRef, Bin: "talosctl",
		Release: "siderolabs/talos", Assets: []tools.Asset{
			{Value: talosRef + "@sha256:aa", Name: "talosctl-linux-amd64"},
			{Value: talosRef + "@sha256:bb", Name: "talosctl-linux-arm64"},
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
		was, now tools.Tool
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

// TestReadPin checks that readPin reads the tag and commit a source pin names, and of a
// Wolfi pin its version and the release it ships.
func TestReadPin(t *testing.T) {
	source := talosSource
	source.Ref, source.Commit = "", ""

	err := readPin(&source, "# A comment.\n"+sourcePin+"\n"+gitPin+"\n")
	if err != nil || source.Ref != talosRef || source.Commit != talosCommit {
		t.Errorf("readPin = %q at %q, %v, want %s at %s",
			source.Ref, source.Commit, err, talosRef, talosCommit)
	}

	wolfi := tools.Tool{Install: installWolfi, Apk: "git"}

	err = readPin(&wolfi, gitPin+"\n")
	if err != nil || wolfi.Ref != "v2.52.0" || wolfi.ApkVersion != "2.52.0-r0" {
		t.Errorf("readPin = %q at %q, %v", wolfi.Ref, wolfi.ApkVersion, err)
	}

	if err = readPin(&source, gitPin+"\n"); err == nil {
		t.Error("readPin found a pin env.yaml does not hold")
	}
}

// TestRechoose checks which form a module takes next, from what each prebuilt
// binary and the build from source reach, and why.
func TestRechoose(t *testing.T) {
	no := func(context.Context, *tools.Tool) error { return unqualified("no") }
	yes := func(context.Context, *tools.Tool) error { return nil }
	netFix := []fix{{xnetID, xnet, xnetFix}}

	cases := []struct {
		name    string
		release func(context.Context, *tools.Tool) error
		reaches []fix // what a binary with no floor reaches
		install string
		floors  map[string]string
		why     reason
	}{
		{
			"nothing qualifies", no, netFix, installSource,
			map[string]string{xnet: xnetFix},
			reason{text: "no prebuilt form qualifies: wolfi: no; release: no"},
		},
		{
			"the release is vulnerable", yes, netFix, installSource,
			map[string]string{xnet: xnetFix},
			reason{text: vulnReason, vulnerable: true},
		},
		{"the release is clean", yes, nil, installRelease, nil, reason{}},
	}
	for _, c := range cases {
		was := talosSource
		was.Floors = map[string]string{xnet: "v0.1.0"}

		got, why, err := rechoose(t.Context(), &was, "cmd/talosctl", forms{
			qualify: map[string]func(context.Context, *tools.Tool) error{
				installWolfi: no, installRelease: c.release,
			},
			fixes: func(_ context.Context, t *tools.Tool, form string) ([]fix, error) {
				if len(t.Floors) > 0 {
					return nil, nil
				}

				if form == installRelease && len(c.reaches) > 0 {
					// Stripped, it seems to reach what the source does not.
					return append(slices.Clone(c.reaches), fix{"GO-2026-7052", xnet, xnetFix}), nil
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
	known := []fix{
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
		no := func(context.Context, *tools.Tool) error { return unqualified("no") }
		f := forms{
			qualify: map[string]func(context.Context, *tools.Tool) error{
				installWolfi: no, installRelease: no,
			},
			fixes: func(_ context.Context, t *tools.Tool, _ string) ([]fix, error) {
				versions := map[string]string{xnet: c.built, stdlib: "v1.27.5"}
				maps.Copy(versions, t.Floors)

				var reached []fix

				for _, k := range known {
					if semver.Compare(versions[k.module], k.version) < 0 {
						reached = append(reached, k)
					}
				}

				return reached, nil
			},
		}

		for _, named := range []bool{false, true} {
			was, env := talosSource, "# Built from source: it signs with minisign.\n"+sourcePin+"\n"
			was.Floors = c.was
			r := record.Record{Install: record.Install{Named: named, Source: &record.SourceInstall{}}}

			if named {
				// Asked for by name, it stays, though the release qualifies.
				f.qualify[installRelease] = func(context.Context, *tools.Tool) error { return nil }
			}

			now, newEnv, err := installedNow(t.Context(), &r, &was, env, f)
			if err != nil || newEnv != env || now.Install != installSource {
				t.Fatalf("%s, named %v: %v, and env.yaml\n%s", c.name, named, err, newEnv)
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

	follows := func(_ context.Context, t *tools.Tool, _ string) ([]fix, error) {
		switch {
		case t.Floors[xnet] == "":
			return []fix{{xnetID, xnet, xnetFix}}, nil
		case t.Floors[brought] == "":
			return []fix{{otherID, brought, "v1.2.0"}}, nil
		}

		return nil, nil
	}

	c := talosSource

	unraised, err := raiseSource(t.Context(), &c, forms{fixes: follows})
	if want := map[string]string{xnet: xnetFix, brought: "v1.2.0"}; err != nil ||
		!maps.Equal(c.Floors, want) {
		t.Errorf("raiseSource = %v, %v, want %v", c.Floors, err, want)
	}

	if len(unraised) != 1 || unraised[0].id != xnetID {
		t.Errorf("raiseSource found %v with no floor, want %s", unraised, xnetID)
	}

	scanned := 0
	never := func(context.Context, *tools.Tool, string) ([]fix, error) {
		scanned++

		return []fix{{otherID, brought, fmt.Sprintf("v1.%d.0", scanned)}}, nil
	}

	_, err = raiseSource(t.Context(), &c, forms{fixes: never})
	if err == nil || scanned != sourceScans {
		t.Errorf("raiseSource = %v after %d scans, want an error after %d", err, scanned, sourceScans)
	}

	broken := errors.New("no network")
	fails := func(context.Context, *tools.Tool, string) ([]fix, error) { return nil, broken }

	_, err = raiseSource(t.Context(), &c, forms{fixes: fails})
	if !errors.Is(err, broken) {
		t.Errorf("raiseSource = %v, want %v", err, broken)
	}
}

// TestScanFails checks that a scan of the build from source that cannot run
// leaves nothing to write, whether the module's form was chosen or asked for by
// name: no floors, which would drop those it has, and no pins.
func TestScanFails(t *testing.T) {
	broken := errors.New("no network")
	no := func(context.Context, *tools.Tool) error { return unqualified("no") }
	f := forms{
		qualify: map[string]func(context.Context, *tools.Tool) error{
			installWolfi: no, installRelease: no,
		},
		fixes: func(context.Context, *tools.Tool, string) ([]fix, error) { return nil, broken },
	}

	for _, named := range []bool{false, true} {
		was := talosSource
		was.Floors = map[string]string{xnet: xnetFix}
		r := record.Record{Install: record.Install{Named: named, Source: &record.SourceInstall{}}}

		now, env, err := installedNow(t.Context(), &r, &was, sourcePin+"\n", f)
		if !errors.Is(err, broken) || now != nil || env != "" {
			t.Errorf("named %v: installedNow = %v, %q, %v, want nothing and %v",
				named, now, env, err, broken)
		}
	}
}

// TestConfirmed checks that a reason names what the build from source reaches
// too, of what a prebuilt binary seems to, and all of it when it reaches none.
func TestConfirmed(t *testing.T) {
	reached, only := fix{xnetID, xnet, xnetFix}, fix{"GO-2026-7052", xnet, xnetFix}
	other := fix{otherID, "example.com/other", "v1.0.0"}

	for _, c := range []struct{ unraised, want []fix }{
		{[]fix{other, reached}, []fix{reached}},
		{nil, []fix{reached, only}},
		{[]fix{other}, []fix{reached, only}},
	} {
		if got := confirmed([]fix{reached, only}, c.unraised); !slices.Equal(got, c.want) {
			t.Errorf("confirmed with %v = %v, want %v", c.unraised, got, c.want)
		}
	}
}

// github answers a request for a release as GitHub does for a repository whose
// latest release is later than the one a module pins.
type github struct{}

func (github) RoundTrip(req *http.Request) (*http.Response, error) {
	status, body := http.StatusNotFound, "{}"

	switch path.Base(req.URL.Path) {
	case "latest":
		status, body = http.StatusOK, `{"tag_name":"v1.14.9"}`
	case talosRef:
		status, body = http.StatusOK, `{"tag_name":"`+talosRef+`"}`
	case "v1.15.0-beta.0":
		status, body = http.StatusOK, `{"tag_name":"v1.15.0-beta.0","prerelease":true}`
	}

	return &http.Response{
		StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}, nil
}

// TestPinnedRelease checks that a pin behind the latest release is judged by its
// own release, which a module Tool writes may not start at.
func TestPinnedRelease(t *testing.T) {
	client := &http.Client{Transport: github{}}

	r, err := pinnedRelease(t.Context(), client, "o/x", talosRef, "")
	if err != nil || r.TagName != talosRef {
		t.Errorf("pinnedRelease = %q, %v, want %s", r.TagName, err, talosRef)
	}

	for _, tag := range []string{"v1.0.0", "v1.15.0-beta.0"} {
		_, err = pinnedRelease(t.Context(), client, "o/x", tag, "")
		if !errors.Is(err, errUnqualified) {
			t.Errorf("pinnedRelease of %s = %v, want it not to qualify", tag, err)
		}
	}

	_, err = latestRelease(t.Context(), client, "o/x", talosRef, "")
	if !errors.Is(err, errUnqualified) {
		t.Errorf("latestRelease of a release behind it = %v, want it not to qualify", err)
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
		f := forms{
			fixes: func(_ context.Context, t *tools.Tool, _ string) ([]fix, error) {
				if c.floors == nil || semver.Compare(t.Raised()[xnet], xnetFix) >= 0 {
					return nil, nil
				}

				return []fix{{xnetID, xnet, xnetFix}}, nil
			},
			required: func(context.Context, *tools.Tool) (map[string]string, error) {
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

	_, err := raiseSource(t.Context(), &b, forms{
		required: func(context.Context, *tools.Tool) (map[string]string, error) { return nil, broken },
	})
	if !errors.Is(err, broken) {
		t.Errorf("raiseSource = %v, want %v", err, broken)
	}
}
