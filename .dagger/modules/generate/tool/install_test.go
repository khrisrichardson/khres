// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tool

import (
	"context"
	"reflect"
	"testing"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/generate/tools"
)

// A branch is built from source, so it excludes a tag and an install that
// takes a release; without a branch, the install is as given.
func TestRefInstall(t *testing.T) {
	for _, tc := range []struct {
		tag, branch, install, want string
		fails                      bool
	}{
		{tag: newTag, install: InstallAuto, want: InstallAuto},
		{branch: mainBranch, install: InstallAuto, want: record.InstallSource},
		{branch: mainBranch, install: record.InstallSource, want: record.InstallSource},
		{tag: newTag, branch: mainBranch, install: InstallAuto, fails: true},
		{branch: mainBranch, install: record.InstallRelease, fails: true},
	} {
		got, err := refInstall(tc.tag, tc.branch, tc.install)
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("refInstall(%q, %q, %q) = %q, %v; want %q, failing %v",
				tc.tag, tc.branch, tc.install, got, err, tc.want, tc.fails)
		}
	}
}

// npm is asked for by name, with the package that publishes the CLI, and pins
// that package's latest version, so it takes no tag.
func TestNpmInstall(t *testing.T) {
	for _, tc := range []struct {
		tag, install, npmPackage string
		fails                    bool
	}{
		{install: record.InstallNpm, npmPackage: widget},
		{install: InstallAuto},
		{install: record.InstallNpm, fails: true},
		{install: InstallAuto, npmPackage: widget, fails: true},
		{install: record.InstallRelease, npmPackage: widget, fails: true},
		{tag: newTag, install: record.InstallNpm, npmPackage: widget, fails: true},
	} {
		if err := npmInstall(tc.tag, tc.install, tc.npmPackage); (err != nil) != tc.fails {
			t.Errorf("npmInstall(%q, %q, %q) = %v; want failing %v",
				tc.tag, tc.install, tc.npmPackage, err, tc.fails)
		}
	}
}

// A CLI's other packages are pinned in name order, each once, and never the
// package that provides the CLI.
func TestRuntimePins(t *testing.T) {
	latest := func(_ context.Context, name string) (string, error) { return name + "-v", nil }
	got, err := runtimePins(t.Context(), []string{"b", "a"}, widget, latest)

	want := []tools.Pin{{Name: "a", Version: "a-v"}, {Name: "b", Version: "b-v"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("runtimePins = %v, %v; want %v", got, err, want)
	}

	for _, names := range [][]string{{"a", "a"}, {widget}} {
		if _, err := runtimePins(t.Context(), names, widget, latest); err == nil {
			t.Errorf("runtimePins accepted %v", names)
		}
	}
}
