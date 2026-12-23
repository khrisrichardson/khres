// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// ShellCheck looks for a script's configuration beside it, then in each
// directory above.
func TestConfigs(t *testing.T) {
	for file, want := range map[string][]string{
		"build.sh":         {".shellcheckrc"},
		"scripts/ci/up.sh": {"scripts/ci/.shellcheckrc", "scripts/.shellcheckrc", ".shellcheckrc"},
	} {
		if got := configs(file); !slices.Equal(got, want) {
			t.Errorf("configs(%q) = %q, want %q", file, got, want)
		}
	}
}

// unknownConfig is the .shellcheckrc whose probe json1-unknown.txt is
// ShellCheck's output for, and knownConfig that of json1-known.txt.
const (
	unknownConfig = "# Rules for every script.\n\nexternal-sources=true\ndisable=all\n" +
		"  disabel=SC2086\nshell=nosuch\nenable=all\n"
	knownConfig = "# ok\nexternal-sources=true\nenable=all\n" +
		"disable=SC2086,SC2250\nsource-path=\"SCRIPTDIR\"\n"
)

// Each line of the file has two of the probe's, a comment or blank one too, so
// a comment's line says which it is about, and a command comes before the
// first directive.
func TestProbe(t *testing.T) {
	want := "#!/bin/sh\n:\n:\n:\n:\n:\n# shellcheck external-sources=true\n:\n" +
		"# shellcheck disable=all\n:\n# shellcheck disabel=SC2086\n:\n" +
		"# shellcheck shell=nosuch\n:\n# shellcheck enable=all\n:\n"
	if got := probe(unknownConfig); got != want {
		t.Errorf("probe =\n%s\nwant\n%s", got, want)
	}

	// The last line may have no newline.
	if got, want := probe("disable=SC1"), "#!/bin/sh\n:\n# shellcheck disable=SC1\n:\n"; got != want {
		t.Errorf("probe =\n%s\nwant\n%s", got, want)
	}
}

// An unknown key and an unknown value are each named with the file, the line
// and the line's text, and a key only a .shellcheckrc may hold is not.
func TestUnknown(t *testing.T) {
	stdout, err := os.ReadFile("testdata/json1-unknown.txt")
	if err != nil {
		t.Fatal(err)
	}

	err = unknown("scripts/.shellcheckrc", unknownConfig, string(stdout))
	if err == nil {
		t.Fatal("unknown = nil, want an error")
	}

	for _, want := range []string{
		`scripts/.shellcheckrc, line 5, "disabel=SC2086": This directive is unknown.`,
		`scripts/.shellcheckrc, line 6, "shell=nosuch": This shell type is unknown.`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("unknown = %v, want %s", err, want)
		}
	}

	if strings.Contains(err.Error(), "external-sources") {
		t.Errorf("unknown = %v, want nothing of external-sources", err)
	}
}

func TestUnknownAcceptsKnown(t *testing.T) {
	stdout, err := os.ReadFile("testdata/json1-known.txt")
	if err != nil {
		t.Fatal(err)
	}

	if err := unknown(".shellcheckrc", knownConfig, string(stdout)); err != nil {
		t.Errorf("unknown = %v, want nil", err)
	}

	// Output that says nothing is not a configuration with nothing unknown.
	if err := unknown(".shellcheckrc", knownConfig, ""); err == nil {
		t.Error("unknown of no output = nil, want an error")
	}
}
