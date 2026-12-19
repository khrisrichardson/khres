// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"strings"
	"testing"
)

// testdata/linters.json is what the pinned golangci-lint, 2.16.0, printed for
// golangci-lint linters --json with this repository's configuration before
// decorder and grouper were turned off and gomodguard_v2 was configured: all
// three were on.
func capturedLinters(t *testing.T) []byte {
	t.Helper()

	linters, err := os.ReadFile("testdata/linters.json")
	if err != nil {
		t.Fatal(err)
	}

	return linters
}

// The positive control: the configuration's settings as they stood, which
// gave goheader and importas theirs and the three others none, with grouper's
// an empty mapping, which is none.
func TestUnconfiguredReportsEnabledWithoutSettings(t *testing.T) {
	const config = `linters:
  settings:
    goheader:
      template: Copyright
    importas:
      no-unaliased: true
    grouper: {}
`

	err := unconfigured(capturedLinters(t), []byte(config))
	if err == nil {
		t.Fatal("unconfigured() = nil, want decorder, gomodguard_v2 and grouper reported")
	}

	for _, name := range []string{"decorder", "gomodguard_v2", "grouper"} {
		if !strings.Contains(err.Error(), "\n"+name+": on with no settings") {
			t.Errorf("unconfigured() = %v, want %s reported", err, name)
		}
	}

	for _, name := range []string{"goheader", "importas", "gomodguard:"} {
		if strings.Contains(err.Error(), "\n"+name) {
			t.Errorf("unconfigured() = %v, want %s left alone", err, name)
		}
	}
}

// The negative control: every linter of the kind that is on has settings.
func TestUnconfiguredPassesConfigured(t *testing.T) {
	const config = `linters:
  settings:
    decorder:
      disable-dec-order-check: false
    goheader:
      template: Copyright
    gomodguard_v2:
      blocked:
      - module: example.com/old
    grouper:
      import-require-single-import: true
    importas:
      no-unaliased: true
`

	if err := unconfigured(capturedLinters(t), []byte(config)); err != nil {
		t.Errorf("unconfigured() = %v, want nil", err)
	}
}

// Output that turns no linter on reads nothing, and a listed linter that
// golangci-lint does not have is a list measured at another version.
func TestUnconfiguredRefusesWhatItCannotJudge(t *testing.T) {
	if err := unconfigured([]byte(`{"Enabled":[],"Disabled":[]}`), nil); err == nil {
		t.Error("unconfigured() with no linter on = nil, want an error")
	}

	err := unconfigured([]byte(`{"Enabled":[{"name":"errcheck"}],"Disabled":[]}`), nil)
	if err == nil || !strings.Contains(err.Error(), "goheader: golangci-lint has no such linter") {
		t.Errorf("unconfigured() with goheader unknown = %v, want it reported", err)
	}
}
