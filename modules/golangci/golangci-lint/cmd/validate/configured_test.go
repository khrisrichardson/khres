// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Configurations at the root of a workspace.
const (
	rootConfig = ".golangci.yml"
	tomlName   = ".golangci.toml"
)

// configFile is the configuration the tests name.
const configFile = "a/.golangci.yaml"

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

	found, err := unconfigured(capturedLinters(t), configFile, []byte(config))
	if err != nil {
		t.Fatalf("unconfigured() = %v", err)
	}

	names := make([]string, 0, len(found))

	for _, message := range found {
		name, _, _ := strings.Cut(message, " ")
		names = append(names, name)
	}

	if want := []string{"decorder", "gomodguard_v2", "grouper"}; !slices.Equal(names, want) {
		t.Errorf("unconfigured() found %q, want %v", found, want)
	}

	run := outcome.NewRun("golangci-lint-validate configured", "test")
	judgeConfiguration(run, map[string][]string{configFile: found})

	if len(run.Results) != len(found) {
		t.Errorf("run holds %d results, want %d", len(run.Results), len(found))
	}

	if got := outcome.Of(run); got != outcome.Findings {
		t.Errorf("outcome = %v, want findings", got)
	}

	for _, r := range run.Results {
		if *r.RuleID != ruleNeedsSettings ||
			*r.Locations[0].PhysicalLocation.ArtifactLocation.URI != configFile {
			t.Errorf("result %s at %s, want %s at %s", *r.RuleID,
				*r.Locations[0].PhysicalLocation.ArtifactLocation.URI, ruleNeedsSettings, configFile)
		}
	}
}

// What is found comes in order of name, whatever order golangci-lint lists the
// linters in.
func TestUnconfiguredSortsWhatItFinds(t *testing.T) {
	linters := `{"Enabled":[{"name":"grouper"},{"name":"decorder"}],"Disabled":[` +
		`{"name":"goheader"},{"name":"gomodguard"},{"name":"gomodguard_v2"},{"name":"importas"}]}`

	found, err := unconfigured([]byte(linters), configFile, nil)
	if err != nil || len(found) != 2 || !strings.HasPrefix(found[0], "decorder ") {
		t.Errorf("unconfigured() = %q, %v, want decorder before grouper", found, err)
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

	found, err := unconfigured(capturedLinters(t), configFile, []byte(config))
	if err != nil || len(found) != 0 {
		t.Fatalf("unconfigured() = %q, %v, want nothing", found, err)
	}

	run := outcome.NewRun("golangci-lint-validate configured", "test")
	judgeConfiguration(run, map[string][]string{configFile: found})

	if got := outcome.Of(run); got != outcome.Clean {
		t.Errorf("outcome = %v, want clean", got)
	}
}

// Output that turns no linter on reads nothing, and a listed linter that
// golangci-lint does not have is a list measured at another version.
func TestUnconfiguredRefusesWhatItCannotJudge(t *testing.T) {
	// Every listed linter is known, and off, so only the lack of any on is wrong.
	off := `{"Enabled":[],"Disabled":[{"name":"decorder"},{"name":"goheader"},` +
		`{"name":"gomodguard"},{"name":"gomodguard_v2"},{"name":"grouper"},{"name":"importas"}]}`
	if _, err := unconfigured([]byte(off), configFile, nil); err == nil {
		t.Error("unconfigured() with no linter on = nil, want an error")
	}

	_, err := unconfigured([]byte(`{"Enabled":[{"name":"errcheck"}],"Disabled":[]}`), configFile, nil)
	if err == nil || !strings.Contains(err.Error(), "goheader: golangci-lint has no such linter") {
		t.Errorf("unconfigured() with goheader unknown = %v, want it reported", err)
	}
}

// Settings are read in each format golangci-lint's configuration is written in,
// an empty mapping is none, and another format is refused, not read as none.
func TestSettingsOf(t *testing.T) {
	for config, contents := range map[string]string{
		rootConfig:         "linters:\n  settings:\n    goheader: {template: x}\n    grouper: {}\n",
		"a/.golangci.yaml": "linters:\n  settings:\n    goheader: {template: x}\n",
		".golangci.json":   `{"linters": {"settings": {"goheader": {"template": "x"}}}}`,
		tomlName:           "[linters.settings.goheader]\ntemplate = \"x\"\n",
	} {
		settings, err := settingsOf(config, []byte(contents))
		if err != nil || len(settings["goheader"]) != 1 || len(settings["grouper"]) != 0 {
			t.Errorf("settingsOf(%s) = %v, %v, want goheader's template", config, settings, err)
		}
	}

	for _, config := range []string{".golangci.ini", tomlName} {
		if settings, err := settingsOf(config, []byte("[linters")); err == nil {
			t.Errorf("settingsOf(%s) = %v, want an error", config, settings)
		}
	}
}

// The configuration golangci-lint names is relative to where it ran, and may be
// above it, or none.
func TestUsedConfig(t *testing.T) {
	for printed, want := range map[string]string{
		`{"absolutePath":"/src/a/.golangci.toml","path":".golangci.toml"}`: "a/.golangci.toml",
		`{"absolutePath":"/src/.golangci.yml","path":"../.golangci.yml"}`:  rootConfig,
		`{"absolutePath":"/src/a","path":""}`:                              "",
	} {
		if got, err := usedConfig("a", printed); err != nil || got != want {
			t.Errorf("usedConfig(%s) = %q, %v, want %q", printed, got, err, want)
		}
	}

	if got, err := usedConfig("a", "none"); err == nil {
		t.Errorf("usedConfig of no JSON = %q, want an error", got)
	}
}
