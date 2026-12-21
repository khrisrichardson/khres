// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestMisnamed(t *testing.T) {
	lines := "WOLFI_GIT: 2.56.1-r3 # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n" +
		"PACKAGES_WOLFI_DEV_OS_NAME_GH: 2.1.0-r0 # kpt-set: ${https://packages.wolfi.dev/os?name=gh}\n" +
		"Each value carries a kpt-set: comment.\n"

	want := []finding{
		{file: "env.yaml", message: "WOLFI_GIT should be PACKAGES_WOLFI_DEV_OS_NAME_GIT"},
	}
	if got := misnamed("env.yaml", lines); !slices.Equal(got, want) {
		t.Errorf("misnamed = %q, want %q", got, want)
	}
}
