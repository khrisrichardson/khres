// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

func TestNewestRelease(t *testing.T) {
	got, err := newestRelease([]string{
		"refs/tags/v1.9.0", "v1.10.0", "v1.11.0-rc.1", "v1.10.1+build", "v2", "latest",
	})
	if err != nil || got != "v1.10.0" {
		t.Errorf("newestRelease = %q, %v; want v1.10.0", got, err)
	}

	if _, err := newestRelease([]string{"v0.1.0-alpha.33"}); err == nil {
		t.Error("newestRelease picked a prerelease when no release exists")
	}
}

func TestSDKMatchesThisModule(t *testing.T) {
	got, err := sdk()
	if err != nil {
		t.Fatal(err)
	}

	if got.Go == "" || !strings.HasPrefix(got.Version, "v") {
		t.Errorf("sdk() = %+v", got)
	}
}
