// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"path"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"dagger/generate/installs"
	"dagger/generate/tools"
)

// talosRef is a release the tests pin.
const talosRef = "v1.14.8"

// talosctlBin is the CLI of that release.
const talosctlBin = "talosctl"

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
		if !errors.Is(err, installs.ErrUnqualified) {
			t.Errorf("pinnedRelease of %s = %v, want it not to qualify", tag, err)
		}
	}

	_, err = latestRelease(t.Context(), client, "o/x", talosRef, "")
	if !errors.Is(err, installs.ErrUnqualified) {
		t.Errorf("latestRelease of a release behind it = %v, want it not to qualify", err)
	}
}

// A release must have a signed asset for each platform the engine runs a container of.
// One for a host's platform is pinned only when it is there and signed.
func TestReleaseAssets(t *testing.T) {
	const (
		bundle    = ".bundle"
		linuxAmd  = "linux-amd64"
		linuxArm  = "linux-arm64"
		darwinAmd = "darwin-amd64"
		darwinArm = "darwin-arm64"
	)

	all := map[string]string{}
	for _, platform := range slices.Concat(tools.ContainerPlatforms, tools.HostPlatforms) {
		all[talosctlBin+"-"+platform] = "sha256:" + platform
		all[talosctlBin+"-"+platform+bundle] = "sha256:signs-" + platform
	}

	for name, c := range map[string]struct {
		lacks string
		want  []string
	}{
		"every platform":           {"", []string{linuxAmd, linuxArm, darwinAmd, darwinArm}},
		"no bundle for a host's":   {darwinAmd + bundle, []string{linuxAmd, linuxArm, darwinArm}},
		"no asset for a container": {linuxArm, nil},
	} {
		t.Run(name, func(t *testing.T) {
			digests := maps.Clone(all)
			delete(digests, talosctlBin+"-"+c.lacks)

			assets, err := releaseAssets(&tools.Tool{Bin: talosctlBin, Ref: talosRef}, digests, bundle)
			if (err == nil) != (c.want != nil) || err != nil && !errors.Is(err, installs.ErrUnqualified) {
				t.Fatalf("releaseAssets: %v", err)
			}

			got := make([]string, len(assets))

			for i, a := range assets {
				got[i] = strings.TrimPrefix(a.Name, talosctlBin+"-")
				if want := talosRef + "@sha256:" + got[i]; a.Value != want {
					t.Errorf("%s is pinned as %s; want %s", a.Name, a.Value, want)
				}
			}

			if !slices.Equal(got, c.want) {
				t.Errorf("pinned for %q; want %q", got, c.want)
			}
		})
	}
}

// TestBuildVariables checks that a package's build is read when a build from source would
// be of the same command, and refused, by what it met, when it would not.
func TestBuildVariables(t *testing.T) {
	const name, module = "main.version", "example.com/widget"

	for _, tc := range []struct {
		path, main, tags, says string
	}{
		{module + "/cmd/widget", "./cmd/widget", "netgo,osusergo", ""},
		{module, ".", "", ""},
		{module + "/cmd/gadget", "./cmd/widget", "", "cmd/gadget"},
		{module, ".", "netgo,fancy", "fancy"},
	} {
		info := &debug.BuildInfo{
			Path: tc.path, Main: debug.Module{Path: module},
			Settings: []debug.BuildSetting{{Key: "-ldflags", Value: "-w -X " + name + "=1.0.0"}},
		}
		if tc.tags != "" {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "-tags", Value: tc.tags})
		}

		got, err := buildVariables(info, tc.main)
		if tc.says == "" {
			if err != nil || got[name] != "1.0.0" {
				t.Errorf("%+v: buildVariables = %q, %v", tc, got, err)
			}

			continue
		}

		if !errors.Is(err, errRebuild) || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%+v: buildVariables = %q, %v; want %v that names %s",
				tc, got, err, errRebuild, tc.says)
		}
	}
}
