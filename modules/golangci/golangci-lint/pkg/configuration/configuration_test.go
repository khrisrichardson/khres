// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package configuration_test

import (
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/pkg/configuration"
)

// Configurations of a workspace.
const (
	yamlName = ".golangci.yml"
	jsonName = ".golangci.json"
	tomlName = ".golangci.toml"
)

// The configuration golangci-lint names is relative to where it ran, and may be
// above it, or none.
func TestUsed(t *testing.T) {
	t.Parallel()

	for printed, want := range map[string]string{
		`{"absolutePath":"/src/a/.golangci.toml","path":".golangci.toml"}`: "a/" + tomlName,
		`{"absolutePath":"/src/.golangci.yml","path":"../.golangci.yml"}`:  yamlName,
		`{"absolutePath":"/src/a","path":""}`:                              "",
	} {
		if got, err := configuration.Used("a", printed); err != nil || got != want {
			t.Errorf("Used(%s) = %q, %v, want %q", printed, got, err, want)
		}
	}

	if got, err := configuration.Used("a", "none"); err == nil {
		t.Errorf("Used of no JSON = %q, want an error", got)
	}
}

// The configuration of a module is the one in the nearest directory at or
// above its own.
func TestGoverning(t *testing.T) {
	t.Parallel()

	configs := []string{yamlName, "a/b/" + tomlName}

	for dir, want := range map[string]string{
		".": configs[0], "a": configs[0], "a/bc": configs[0], "a/b": configs[1], "a/b/c/d": configs[1],
	} {
		if got := configuration.Governing(dir, configs); got != want {
			t.Errorf("%s: got %s, want %s", dir, got, want)
		}
	}

	if got := configuration.Governing("a", configs[1:]); got != "" {
		t.Errorf("a module below no configuration: got %s, want none", got)
	}
}

// A configuration that sets something is a choice, and so is one that sets
// nothing and says why. One with no reason is not, and one in JSON cannot be.
func TestChosen(t *testing.T) {
	t.Parallel()

	const (
		version = "version: \"2\"\n"
		refused = "give the reason"
	)

	for name, c := range map[string]struct {
		config, contents, want string
	}{
		"settings":              {yamlName, version + "linters: {default: all}\n", ""},
		"a setting that is off": {yamlName, version + "run: {tests: false}\n", ""},
		"a list":                {yamlName, "formatters:\n  enable: [gofmt]\n", ""},
		"settings in JSON":      {jsonName, `{"version": "2", "linters": {"default": "all"}}`, ""},
		"settings in TOML":      {tomlName, "version = \"2\"\n[linters]\ndefault = \"all\"\n", ""},
		"a reason above":        {yamlName, "# The defaults are enough here.\n" + version, ""},
		"a reason beside":       {yamlName, "version: \"2\" # the defaults do\n", ""},
		"a reason in TOML":      {tomlName, "#the defaults do\nversion = \"2\"\n", ""},
		"no reason":             {yamlName, version, refused},
		"no reason in TOML":     {tomlName, "version = \"2\"\n[linters]\n", refused},
		"empty":                 {yamlName, "", refused},
		"empty values":          {yamlName, version + "linters:\n  enable: []\nrun:\n", refused},
		"an empty comment":      {yamlName, "#\n# \n##\n" + version, refused},
		"nothing set in JSON":   {jsonName, `{"version": "2"}`, "JSON has no comment"},
		"not YAML":              {yamlName, "a: [", "read the configuration"},
		"another format":        {".golangci.ini", "", "not .ini"},
	} {
		err := configuration.Chosen(c.config, []byte(c.contents))
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Chosen = %v, want %q", name, err, c.want)
		}
	}
}

// The error names each directory with no configuration.
func TestMissing(t *testing.T) {
	t.Parallel()

	if err := configuration.Missing("a", "b/c"); !strings.Contains(err.Error(), "for a, b/c,") {
		t.Errorf("Missing = %v, want both directories named", err)
	}
}

// The time a run may take is read in each format, and a configuration that sets
// none, or none above 0, sets no limit, as golangci-lint takes it.
func TestTimeout(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		config, contents string
		want             time.Duration
	}{
		{yamlName, "run:\n  timeout: 15m\n", 15 * time.Minute},
		{jsonName, `{"run": {"timeout": "1m30s"}}`, 90 * time.Second},
		{tomlName, "[run]\ntimeout = \"2s\"\n", 2 * time.Second},
		{yamlName, "version: \"2\"\n", 0},
		{yamlName, "run:\n  timeout: 0s\n", 0},
		{yamlName, "run:\n  timeout: -1s\n", 0},
	} {
		got, err := configuration.Timeout(c.config, []byte(c.contents))
		if err != nil || got != c.want {
			t.Errorf("Timeout(%q) = %v, %v, want %v", c.contents, got, err, c.want)
		}
	}

	for _, contents := range []string{"run:\n  timeout: soon\n", "run: [\n"} {
		if got, err := configuration.Timeout(yamlName, []byte(contents)); err == nil {
			t.Errorf("Timeout(%q) = %v, want an error", contents, got)
		}
	}
}
