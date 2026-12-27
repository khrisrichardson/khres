// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"dagger.io/dagger/core"

	// locked's own tests import it, and Dagger's SDK, which tidies this module with
	// them, gives it only the packages this module imports.
	_ "github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked/lockedtest"
)

// TestBuilds checks that the platforms Wolfi builds its packages for are taken, and
// that any other is refused by name.
func TestBuilds(t *testing.T) {
	for _, platform := range lockPlatforms {
		if err := builds(platform); err != nil {
			t.Error(err)
		}
	}

	for _, platform := range []core.Platform{
		"darwin/arm64", "linux/riscv64", "linux/arm/v7", "linux",
	} {
		err := builds(platform)
		if err == nil || !strings.Contains(err.Error(), string(platform)) {
			t.Errorf("builds(%q) = %v, want an error that names it", platform, err)
		}
	}
}
