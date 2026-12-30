// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package behind

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

func TestEmpty(t *testing.T) {
	for allowed, want := range map[string]bool{
		"<0.39.0": false, "~0.38 <0.39.0": false, ">0.38 <0.39.0": true, ">0.38.4 <0.39.0": false,
		">=0.39.0 <0.39.0": true, "~0.37 <0.39.0 || >=1.0.0 <0.39.0": false, ">0.38.4 <0.38.5": true,
		">=1.0.0 <0.39.0 || ~0.39 <0.39.0": true, "^0.38.1 <=0.38.1": false, "<=0.38.0-beta.1": false,
		">1 <3.0.0": false, ">0.38 <0.40.0": false, ">=0.0.0": false, "not a range": false,
	} {
		if got := empty(allowed); got != want {
			t.Errorf("empty(%q) = %t, want %t", allowed, got, want)
		}
	}
}

func TestPassed(t *testing.T) {
	const minors, patches, running = "0.{{minor}}", "0.{{minor}}.{{patch}}", "1.38.2"

	for _, c := range []struct {
		template, server, client string
		want                     bool
	}{
		{minors, running, "v0.38.9", false},
		{minors, running, "v0.39.0-alpha.0", true},
		{minors, running, "v0.0.0-20260101000000-0123456789ab", false},
		{"{{major}}.{{minor}}", "2.1.0", "v1.9.0", false},
		{"{{major}}.{{minor}}", "2.1.0", "v3.0.0", true},
		{patches, running, "v0.38.2", false},
		{patches, running, "v0.38.3-rc.1", true},
		{patches, "1.38.0-rc.1", "v0.38.0", true},
		{patches, "1.38.2-r0", "v0.38.2", false},
		{patches, "1.38.2-r0", "v0.38.3", true},
	} {
		of, err := boundOf(c.template, &marker.Pin{Purl: "pkg:github/example/server", Version: c.server})
		if err != nil {
			t.Fatal(err)
		}

		if got, err := of.passed(c.client); err != nil || got != c.want {
			t.Errorf("%s of server %s: passed(%s) = %t, %v, want %t", c.template, c.server, c.client,
				got, err, c.want)
		}
	}
}

// What says how a server was packaged is no part of its clients' limit, and what makes it a
// pre-release is.
func TestBoundOfSuffix(t *testing.T) {
	const (
		apk, image  = "pkg:apk/wolfi/server", "pkg:oci/server?repository_url=example.com/server"
		tag, module = "pkg:github/example/server", "pkg:golang/example.com/server"
		released    = "<=1.4.0"
	)

	for _, c := range []struct{ purl, version, want string }{
		{apk, "1.4.0-r0", released},
		{apk, "1.4.0-r12", released},
		{image, "v1.4.0-debian-12", released},
		{image, "1.4.0-dev", released},
		{image, "1.4.0-1", released},
		{image, "v1.4.0-prebuilt", released},
		{image, "v1.4.0-rc.1", "<=1.4.0-rc.1"},
		{image, "v1.4.0-RC1", "<=1.4.0-RC1"},
		{image, "v1.4.0-rc.1-debian-12", "<=1.4.0-rc.1"},
		{image, "v1.4.0-beta-alpine3.20", "<=1.4.0-beta"},
		{tag, "v1.4.0-alpha.1.2", "<=1.4.0-alpha.1.2"},
		{image, "1.4.0-dev.20261201", "<=1.4.0-dev.20261201"},
		{image, "1.4.0-nightly.20261201", "<=1.4.0-nightly.20261201"},
		{image, "1.4.0-canary", "<=1.4.0-canary"},
		{image, "1.4.0-next.3-alpine", "<=1.4.0-next.3"},
		{tag, "v1.4.0-M2", "<=1.4.0-M2"},
		{tag, "v1.4.0+build", released},
		{module, "v1.4.0-debian-12", "<=1.4.0-debian-12"},
		{module, "v1.4.1-0.20260101000000-0123456789ab", "<=1.4.1-0.20260101000000-0123456789ab"},
	} {
		of, err := boundOf("{{major}}.{{minor}}.{{patch}}", &marker.Pin{Purl: c.purl, Version: c.version})
		if err != nil {
			t.Fatal(err)
		}

		if got := of.allowed(); got != c.want {
			t.Errorf("a client of %s at %s may be %s, want %s", c.purl, c.version, got, c.want)
		}
	}
}
