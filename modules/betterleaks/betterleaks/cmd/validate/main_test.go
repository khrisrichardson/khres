// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"testing"
)

func TestRevision(t *testing.T) {
	for name, tc := range map[string]struct {
		parents []string
		want    string
	}{
		"a root commit": {nil, "h"},
		"a commit":      {[]string{"p"}, "p..h"},
		"a merge":       {[]string{"p", "q"}, "p..h"},
	} {
		if got := revision("h", tc.parents); got != tc.want {
			t.Errorf("%s: revision = %q, want %q", name, got, tc.want)
		}
	}
}

// No scan sends a secret to its provider, whatever the environment asks for.
func TestFlagsSendNothing(t *testing.T) {
	for _, flag := range []string{"--validate=false", "--analyze=false"} {
		if !slices.Contains(flags, flag) {
			t.Errorf("flags = %q lack %s", flags, flag)
		}
	}
}

// A scan goes by the workspace's own configuration: .betterleaks.toml before .gitleaks.toml,
// the order in which betterleaks 1 looked for them. Since 2 it looks for neither, and is told.
func TestConfigOf(t *testing.T) {
	const (
		betterleaks = ".betterleaks.toml"
		gitleaks    = ".gitleaks.toml"
	)

	for name, tc := range map[string]struct{ files, want []string }{
		"none":          {[]string{"a/" + betterleaks}, nil},
		"betterleaks's": {[]string{betterleaks}, []string{"--config=" + betterleaks}},
		"gitleaks's":    {[]string{gitleaks}, []string{"--config=" + gitleaks}},
		"both":          {[]string{gitleaks, betterleaks}, []string{"--config=" + betterleaks}},
	} {
		got, err := configOf(func(name string) (bool, error) {
			return slices.Contains(tc.files, name), nil
		})
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: configOf = %q, %v; want %q", name, got, err, tc.want)
		}
	}

	// A configuration that may be there and can't be read is not one that is missing.
	unread := errors.New("unread")
	fails := func(string) (bool, error) { return false, unread }

	if got, err := configOf(fails); !errors.Is(err, unread) {
		t.Errorf("configOf = %q, %v; want %v", got, err, unread)
	}
}
