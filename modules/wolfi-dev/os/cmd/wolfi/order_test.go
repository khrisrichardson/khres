// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"os"
	"testing"

	"chainguard.dev/apko/pkg/apk/apk"

	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// orderedVersions is versions whose apk order differs from their strings' or
// turns on a suffix: a revision past 9, a minor past 9, the pre-release and
// post-release suffixes, a letter, and a snapshot.
var orderedVersions = []string{
	"1.9-r0", "1.10-r0", "2.56.1-r4", "2.56.1-r10", "1.2.3-r0", "1.2.3a-r0",
	"1.2.3_alpha1-r0", "1.2.3_beta2-r0", "1.2.3_rc1-r0", "1.2.3_p1-r0",
	"1.2.3_git20240101-r0", "0_git20231205-r1",
}

// wolfios orders Wolfi versions as apko, which installs them, does: over every
// version this module's lock holds and the versions above, each pair compares
// the same both ways. A floor that disagreed with apk would raise a pin to a
// version apk takes for an older one.
func TestOrderAgreesWithApko(t *testing.T) {
	data, err := os.ReadFile(lockFile)
	if err != nil {
		t.Fatal(err)
	}

	var lock struct {
		Contents struct {
			Packages []struct {
				Version string `json:"version"`
			} `json:"packages"`
		} `json:"contents"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		t.Fatal(err)
	}

	versions := orderedVersions
	for _, p := range lock.Contents.Packages {
		versions = append(versions, p.Version)
	}

	if len(versions) == len(orderedVersions) {
		t.Fatalf("%s holds no package version", lockFile)
	}

	for _, a := range versions {
		for _, b := range versions {
			if want, got := apkOrder(t, a, b), wolfiosOrder(t, a, b); got != want {
				t.Errorf("wolfios orders %s against %s as %d, apko as %d", a, b, got, want)
			}
		}
	}
}

// apkOrder orders a and b as apko does.
func apkOrder(t *testing.T, a, b string) int {
	t.Helper()

	va, err := apk.ParseVersion(a)
	if err != nil {
		t.Fatalf("apko parses %s: %v", a, err)
	}

	vb, err := apk.ParseVersion(b)
	if err != nil {
		t.Fatalf("apko parses %s: %v", b, err)
	}

	return apk.CompareVersions(va, vb)
}

// wolfiosOrder orders a and b as wolfios does.
func wolfiosOrder(t *testing.T, a, b string) int {
	t.Helper()

	order, err := wolfios.CompareVersions(a, b)
	if err != nil {
		t.Fatalf("wolfios orders %s against %s: %v", a, b, err)
	}

	return order
}
