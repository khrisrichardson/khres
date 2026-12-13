// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

const (
	own        = "github.com/khrisrichardson/khres/"
	git        = "toolchains/git/git"
	apk        = "toolchains/alpinelinux/apk-tools"
	krmLibrary = "toolchains/kubernetes-sigs/kustomize"
	setters    = "toolchains/kptdev/krm-functions-catalog/pkg"
)

// paths gives each module directory the module path the workspace uses.
var paths = map[string]string{
	git: own + git, apk: own + apk, krmLibrary: own + krmLibrary, setters: own + setters,
}

// The pin transformers git/git and apk-tools, which builds on git/git, and the
// KRM libraries both replace: the KRM library and the setters it reads with.
var sample = []function{
	{root: git, modules: []string{git, krmLibrary, setters}},
	{root: apk, modules: []string{apk, git, krmLibrary, setters}},
}

// Every module a function is built from gets a rule file, and each function's
// api package one more; the library is the replaced module that is no function.
func TestRulesFiles(t *testing.T) {
	files, err := rules(sample, paths)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		apk + "/" + config, apk + "/api/" + config,
		git + "/" + config, git + "/api/" + config,
		setters + "/" + config, krmLibrary + "/" + config,
	}
	if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, want) {
		t.Errorf("rules() files = %q, want %q", got, want)
	}

	for file, contents := range files {
		if !strings.HasPrefix(contents, generated) {
			t.Errorf("%s does not start with the generated header", file)
		}
	}
}

// A function's module denies Dagger only; a library also denies the rest of the
// workspace but the libraries; an api package allows the workspace only through
// the libraries.
func TestRulesContents(t *testing.T) {
	files, err := rules(sample, paths)
	if err != nil {
		t.Fatal(err)
	}

	const (
		denyDagger = "- action: deny\n  regexp: ^(dagger\\.io|dagger)/\n"
		denyOwn    = "- action: deny\n  regexp: ^github\\.com/khrisrichardson/khres/\n"
		allowLib   = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
			"toolchains/kubernetes-sigs/kustomize(/|$)\n"
		allowSetters = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
			"toolchains/kptdev/krm-functions-catalog/pkg(/|$)\n"
		allowLibs = allowSetters + allowLib
	)
	for file, want := range map[string]string{
		git + "/" + config:        "rules:\n" + denyDagger,
		krmLibrary + "/" + config: "rules:\n" + denyOwn + allowLibs + denyDagger,
		setters + "/" + config:    "rules:\n" + denyOwn + allowLibs + denyDagger,
		git + "/api/" + config:    "rules:\n" + denyOwn + allowLibs,
	} {
		_, rules, ok := strings.Cut(files[file], "rules:\n")
		if !ok || "rules:\n"+rules != want {
			t.Errorf("%s rules =\n%s\nwant\n%s", file, "rules:\n"+rules, want)
		}
	}
}

// Without a library there is nothing an api package may depend on.
func TestRulesNeedALibrary(t *testing.T) {
	if _, err := rules([]function{{root: git, modules: []string{git}}}, paths); err == nil {
		t.Error("rules() accepted pin transformers that replace no library")
	}
}
