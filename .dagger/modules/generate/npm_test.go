// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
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
		{tag: sdkVersion, install: installNpm, npmPackage: widget, fails: true},
	} {
		if err := npmInstall(tc.tag, tc.install, tc.npmPackage); (err != nil) != tc.fails {
			t.Errorf("npmInstall(%q, %q, %q) = %v; want failing %v",
				tc.tag, tc.install, tc.npmPackage, err, tc.fails)
		}
	}
}

// An npm CLI's executable is its package's name, less any scope.
func TestNpmBin(t *testing.T) {
	for name, want := range map[string]string{widget: widget, "@example/widget": widget} {
		if got := npmBin(name); got != want {
			t.Errorf("npmBin(%q) = %q, want %q", name, got, want)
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

	want := []pin{{Name: "a", Version: "a-v"}, {Name: "b", Version: "b-v"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("runtimePins = %v, %v; want %v", got, err, want)
	}

	for _, names := range [][]string{{"a", "a"}, {widget}} {
		if _, err := runtimePins(context.Background(), names, widget, latest); err == nil {
			t.Errorf("runtimePins accepted %v", names)
		}
	}
}

// An npm CLI's module installs it through the npm module, lazily, with the
// generator that writes its lockfile, and nothing of the Wolfi or Go installs.
func TestRenderNpm(t *testing.T) {
	tc := renderable(t, frameworkFlag, false, installNpm)
	tc.Runtime = []pin{{Name: "widget-rules", Version: "5.1.4"}}
	rendered := map[string]string{}

	for _, name := range []string{flagTmpl, goModTmpl, envTmpl, readmeTmpl} {
		src, err := render(name, tc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		rendered[name] = src
	}

	checks := map[string]struct{ has, lacks []string }{
		flagTmpl: {
			has: []string{
				`"dagger/widget/internal/dagger/clients/npm"`,
				`npm.New().Install(core.NewCurrentModule().Source(), bin)`,
				"func (*Widget) Lock(ctx context.Context, ws *dagger.Workspace)",
				"+generate", ") *Widget {", "return m.container().",
				`setter = "https://www.npmjs.com/package/@example/widget"`,
				"ran := m.container().WithExec(m.Args,",
				"func (m *Widget) Ctr() *dagger.Container {",
				"func (m *Widget) Version(", "m.probe(ctx, run, version)",
				// Version installs from what Lock writes, so it runs after Lock.
				`Inputs: []string{"**/package.json", "**/package-lock.json"},`,
			},
			lacks: []string{"wolfios", "clients/wolfi", "Binary()", "WithCtr", "m.Ctr", `"slices"`},
		},
		goModTmpl: {lacks: []string{wolfiModule}},
		envTmpl: {has: []string{
			"WWW_NPMJS_COM_PACKAGE_EXAMPLE_WIDGET: 1.14.7 # pin: pkg:npm/@example/widget # kpt-set: " +
				"${https://www.npmjs.com/package/@example/widget}\n" +
				"WWW_NPMJS_COM_PACKAGE_WIDGET_RULES: 5.1.4 # pin: pkg:npm/widget-rules # kpt-set: " +
				"${https://www.npmjs.com/package/widget-rules}",
		}},
		readmeTmpl: {has: []string{
			"[`@example/widget`](https://www.npmjs.com/package/@example/widget)", "`widget/lock`",
		}},
	}
	for name, c := range checks {
		for _, want := range c.has {
			if !strings.Contains(rendered[name], want) {
				t.Errorf("%s lacks %q:\n%s", name, want, rendered[name])
			}
		}

		for _, unwanted := range c.lacks {
			if strings.Contains(rendered[name], unwanted) {
				t.Errorf("%s has %q:\n%s", name, unwanted, rendered[name])
			}
		}
	}
}
