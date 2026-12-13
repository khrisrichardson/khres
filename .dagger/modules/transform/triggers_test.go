// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"
)

// Values the trigger tests share.
const (
	triggerWorkflow = ".github/workflows/e2e.yaml"
	appName         = "app"
	appDir          = "toolchains/a/app/cmd/app"
	libDir          = "toolchains/b/lib/cmd/lib"
	baseDir         = "toolchains/c/base/cmd/base"
)

// testClosure is three modules, app calling lib and lib calling base, where
// app includes a shared package and a file of its own directory.
func testClosure() closure {
	return closure{
		modules: map[string]string{
			appName: appDir, "lib": libDir, "base": baseDir, "other": "toolchains/d/o",
		},
		clients: map[string][]string{appDir: {libDir}, libDir: {baseDir}},
		includes: map[string][]string{
			appDir: {
				"toolchains/shared/pkg/go.mod", "toolchains/shared/pkg/x/*.go", "toolchains/shared/pkg/x/*.s",
				appDir + "/**/*_test.go",
			},
		},
	}
}

// paths reaches clients of clients, keeps what a module includes from
// elsewhere, and leaves out what lies under a directory it already names.
func TestClosurePaths(t *testing.T) {
	got, err := testClosure().paths([]string{appName})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		appDir + "/**", libDir + "/**", baseDir + "/**",
		"toolchains/shared/pkg/go.mod", "toolchains/shared/pkg/x/*",
	}
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Errorf("paths = %q, want %q", got, want)
	}

	if _, err := testClosure().paths([]string{"missing"}); err == nil {
		t.Error("paths found a module dagger.toml does not record")
	}
}

// calls reads each module a script calls and each --source it passes, and
// refuses a --source only the run knows.
func TestCalls(t *testing.T) {
	modules, sources, err := calls([]string{
		"dagger call app --name=x \\\n  cluster --source=clusters --template=a.yaml",
		"dagger  call lib run --source ./data/",
	})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(modules, []string{appName, "lib"}) ||
		!slices.Equal(sources, []string{"clusters", "data"}) {
		t.Errorf("calls = %q, %q", modules, sources)
	}

	if _, _, err := calls([]string{`dagger call app --source="$DIR"`}); err == nil {
		t.Error("calls took a --source only the run knows")
	}
}

// e2eWorkflow is a workflow with a hand-written paths filter, as the omni
// workflow had.
const e2eWorkflow = `# A comment that stays.
name: e2e
on:
  pull_request:
    paths:
    - .github/workflows/e2e.yaml
    - toolchains/a/**
  schedule:
  - cron: "47 6 * * *"
jobs:
  cluster:
    runs-on: ubuntu-24.04
    steps:
    - uses: actions/checkout@v6
    - run: |
        dagger call app cluster --source=clusters
`

// withTriggers writes the paths of what the workflow calls in place of its
// own, leaving every other line as it was, and stays put once written.
func TestWithTriggers(t *testing.T) {
	got, err := withTriggers(triggerWorkflow, e2eWorkflow, testClosure())
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Replace(e2eWorkflow, `    - .github/workflows/e2e.yaml
    - toolchains/a/**
`, `    - .github/workflows/e2e.yaml
    - dagger.toml
    - clusters/**
    - toolchains/a/app/cmd/app/**
    - toolchains/b/lib/cmd/lib/**
    - toolchains/c/base/cmd/base/**
    - toolchains/shared/pkg/go.mod
    - toolchains/shared/pkg/x/*
`, 1)
	if got != want {
		t.Errorf("withTriggers =\n%s\nwant\n%s", got, want)
	}

	again, err := withTriggers(triggerWorkflow, got, testClosure())
	if err != nil || again != got {
		t.Errorf("withTriggers rewrote what it wrote: %v\n%s", err, again)
	}
}

// withTriggers leaves a workflow with no paths filter alone, and refuses one
// whose filter nothing it calls can derive.
func TestWithTriggersRefuses(t *testing.T) {
	plain := "name: check\non:\n  pull_request:\njobs: {}\n"
	if got, err := withTriggers(triggerWorkflow, plain, testClosure()); err != nil || got != plain {
		t.Errorf("withTriggers = %q, %v; want it unchanged", got, err)
	}

	noCall := strings.Replace(e2eWorkflow, "dagger call app", "make", 1)
	if _, err := withTriggers(triggerWorkflow, noCall, testClosure()); err == nil {
		t.Error("withTriggers derived paths for a workflow that runs no dagger call")
	}
}
