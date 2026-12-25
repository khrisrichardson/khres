// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"reflect"
	"testing"

	"dagger/generate/tools"
)

// npm is asked for by name, with the package that publishes the CLI, and pins
// that package's latest version, so it takes no tag.
func TestNpmInstall(t *testing.T) {
	for _, tc := range []struct {
		tag, install, npmPackage string
		fails                    bool
	}{
		{install: installNpm, npmPackage: widget},
		{install: installAuto},
		{install: installNpm, fails: true},
		{install: installAuto, npmPackage: widget, fails: true},
		{install: installRelease, npmPackage: widget, fails: true},
		{tag: newTag, install: installNpm, npmPackage: widget, fails: true},
	} {
		if err := npmInstall(tc.tag, tc.install, tc.npmPackage); (err != nil) != tc.fails {
			t.Errorf("npmInstall(%q, %q, %q) = %v; want failing %v",
				tc.tag, tc.install, tc.npmPackage, err, tc.fails)
		}
	}
}

// The latest dist-tag names the version pinned, which must provide the CLI's
// executable when one is asked for.

// A CLI's other packages are pinned in name order, each once, and never the
// package that provides the CLI.
func TestRuntimePins(t *testing.T) {
	latest := func(_ context.Context, name string) (string, error) { return name + "-v", nil }
	got, err := runtimePins(context.Background(), []string{"b", "a"}, widget, latest)

	want := []tools.Pin{{Name: "a", Version: "a-v"}, {Name: "b", Version: "b-v"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("runtimePins = %v, %v; want %v", got, err, want)
	}

	for _, names := range [][]string{{"a", "a"}, {widget}} {
		if _, err := runtimePins(context.Background(), names, widget, latest); err == nil {
			t.Errorf("runtimePins accepted %v", names)
		}
	}
}
