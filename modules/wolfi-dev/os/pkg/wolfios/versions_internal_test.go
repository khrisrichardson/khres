// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package wolfios

import (
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// pinnedVersion is the version of a Wolfi package that is pinned here, and fixVersion one
// that fixes an advisory.
const (
	pinnedVersion = "3.1.6-r3"
	fixVersion    = "3.1.7-r0"
)

// Floor moves a pin to the highest fix above it, in apk's order rather than
// the strings', and never below the pin.
func TestFloor(t *testing.T) {
	for _, c := range []struct {
		name, version string
		fixes         []string
		want          string
	}{
		{"below two fixes", pinnedVersion, []string{fixVersion, "3.1.6-r9"}, fixVersion},
		{"apk's order", "1.9-r0", []string{"1.10-r0"}, "1.10-r0"},
		{"a revision", "2.56.1-r4", []string{"2.56.1-r10"}, "2.56.1-r10"},
		{"every fix below", fixVersion, []string{pinnedVersion, "2.0-r0"}, fixVersion},
		{"at the fix", fixVersion, []string{fixVersion}, fixVersion},
		{"at the fix, written otherwise", fixVersion, []string{"3.1.7-r00"}, fixVersion},
		{"no fix", fixVersion, nil, fixVersion},
	} {
		got, err := Floor(c.version, c.fixes)
		if err != nil || got != c.want {
			t.Errorf("%s: Floor(%s, %v) = %q, %v, want %q", c.name, c.version, c.fixes, got, err, c.want)
		}
	}

	if _, err := Floor(fixVersion, []string{"not a version"}); err == nil {
		t.Error("Floor with a fix that is no version succeeded")
	}
}

// Importing wolfios registers apk's order for a Wolfi pin's values, so a floor
// may raise one, and no order for a setter that pins no Wolfi package.
func TestOrderRegistered(t *testing.T) {
	got, err := khrespins.SourceSetters().Order(Setter("nodejs-26"), "26.9.0-r0", "26.15.1-r0")
	if err != nil || got != -1 {
		t.Errorf("Order(26.9.0-r0, 26.15.1-r0) = %d, %v, want -1 in apk's order", got, err)
	}

	got, err = khrespins.GoPins().Order(Setter("nodejs-26"), "26.9.0-r0", "26.15.1-r0")
	if err != nil || got != -1 {
		t.Errorf("Order of a Go file's pin = %d, %v, want -1 in apk's order", got, err)
	}

	if _, err := khrespins.SourceSetters().Order(BaseSetter, "a", "b"); err == nil {
		t.Errorf("Order of ${%s}, which pins no Wolfi package, succeeded", BaseSetter)
	}
}
