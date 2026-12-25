// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/pkg/project"

	"dagger/validate/finding"
)

func TestMissingSections(t *testing.T) {
	const file = "modules/o/r/README.md"

	readme := "# o/r\n\n<!-- BEGIN modules -->\n<!-- END modules -->\n\n<!-- BEGIN running -->\n"

	got := missingSections(file, readme, []string{project.ModulesSection, project.RunningSection})
	want := []finding.Finding{{
		URI: file, Rule: "readme-lacks-section",
		Message: "no running section; add <!-- BEGIN running --> and <!-- END running --> where it goes",
	}}

	if !slices.Equal(got, want) {
		t.Errorf("missingSections() = %q, want %q", got, want)
	}
}
