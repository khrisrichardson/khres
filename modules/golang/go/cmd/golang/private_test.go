// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"testing"
)

// team is a pattern of private modules.
const team = "example.com/team"

// The directories are those of the private modules, whose paths a proxy escapes.
func TestPrivateDirs(t *testing.T) {
	dirs, err := privateDirs(
		[]string{"example.com/team/!app/v2/@v/", "example.com/team/api/@v"}, "other.example,"+team)
	if want := []string{
		"example.com/team/!app/v2/@v", "example.com/team/api/@v",
	}; err != nil || !slices.Equal(dirs, want) {
		t.Errorf("privateDirs = %v, %v; want %v", dirs, err, want)
	}
}

// A module that the patterns do not name is refused, as every one is without patterns.
func TestPrivateDirsNotNamed(t *testing.T) {
	for _, patterns := range []string{"", team} {
		if _, err := privateDirs(
			[]string{"example.com/teamwork/@v"}, patterns); !errors.Is(err, errNotPrivate) {
			t.Errorf("privateDirs with %q = %v; want %v", patterns, err, errNotPrivate)
		}
	}
}

// A directory that names no module is an error.
func TestPrivateDirsNoModule(t *testing.T) {
	for _, dir := range []string{"@v", "example.com/Team/@v"} {
		if _, err := privateDirs([]string{dir}, team); err == nil {
			t.Errorf("privateDirs of %s: want an error", dir)
		}
	}
}
