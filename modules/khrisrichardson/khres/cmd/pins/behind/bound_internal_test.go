// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package behind

import "testing"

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
	} {
		of, err := boundOf(c.template, c.server)
		if err != nil {
			t.Fatal(err)
		}

		if got, err := of.passed(c.client); err != nil || got != c.want {
			t.Errorf("%s of server %s: passed(%s) = %t, %v, want %t", c.template, c.server, c.client,
				got, err, c.want)
		}
	}
}
