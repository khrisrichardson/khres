// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"maps"
	"strings"
	"testing"
)

// errNone is the error EnvPins is given for an env.yaml that pins nothing.
var errNone = errors.New("pins no example package")

// keepExample keeps the setters of example packages, named after the prefix,
// and fails on one that names its package with a query.
func keepExample(setter string) (name string, kept bool, err error) {
	name, kept = strings.CutPrefix(setter, "https://example.com/")
	if kept && strings.Contains(name, "?") {
		return "", true, errors.New("a query")
	}

	return name, kept, nil
}

// EnvPins reads the kept setters' packages and versions and leaves the rest.
func TestEnvPins(t *testing.T) {
	env := `# The tools.
A: 1.2.3 # kpt-set: ${https://example.com/a}
BASE: latest@sha256:f4 # kpt-set: ${cgr.dev/chainguard/wolfi-base}
B: 4.5.6 # kpt-set: ${https://example.com/b}
`

	got, err := EnvPins([]byte(env), keepExample, errNone)
	if want := map[string]string{"a": "1.2.3", "b": "4.5.6"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("EnvPins = %v, %v; want %v", got, err, want)
	}

	base := "BASE: latest # kpt-set: ${cgr.dev/chainguard/wolfi-base}\n"
	if _, err := EnvPins([]byte(base), keepExample, errNone); !errors.Is(err, errNone) {
		t.Errorf("EnvPins of no kept pin = %v, want %v", err, errNone)
	}

	for _, bad := range []string{
		"A: 1 # kpt-set: no setter here\n",
		"A: 1 # kpt-set: ${https://example.com/a?x}\n",
		"A: 1 # kpt-set: ${https://example.com/}\n",
		"A: 1 # kpt-set: ${https://example.com/a}\nB: 2 # kpt-set: ${https://example.com/a}\n",
	} {
		if got, err := EnvPins([]byte(bad), keepExample, errNone); err == nil || errors.Is(err, errNone) {
			t.Errorf("EnvPins(%q) = %v, %v; want an error", bad, got, err)
		}
	}
}
