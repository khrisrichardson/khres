// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	pathpkg "path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
)

const (
	own        = "github.com/khrisrichardson/khres/"
	git        = "modules/git/git"
	apk        = "modules/alpinelinux/apk-tools"
	krmLibrary = "modules/kubernetes-sigs/kustomize"
	setters    = "modules/kptdev/krm-functions-catalog/pkg"
	engine     = "modules/khrisrichardson/khres/engine"

	// kustomization is a package of the KRM library's module that imports
	// the engine, which depends on Dagger.
	kustomization = own + krmLibrary + "/pkg/kustomization"
	// engineWorkspace is the engine's package kustomization imports.
	engineWorkspace = own + engine + "/workspace"
	// daggerCore is the Dagger SDK's package the engine imports.
	daggerCore = "dagger.io/dagger/core"

	allow = "allow"
	deny  = "deny"
)

// The KRM functions git/git and apk-tools, which builds on git/git.
var sample = []krmfunction.Function{
	{Path: own + git, Module: git, Main: git + "/cmd/transform", API: git + "/api/v1alpha1"},
	{Path: own + apk, Module: apk, Main: apk + "/cmd/transform", API: apk + "/api/v1alpha1"},
}

// The packages the sample's KRM functions and Transformer APIs reach, as go
// list finds them: their own, and those of the KRM libraries they import.
var reached = []golist.Package{
	{ImportPath: own + git + "/cmd/transform", Module: own + git},
	{ImportPath: own + git + "/api/v1alpha1", Module: own + git},
	{ImportPath: own + git + "/internal/transform", Module: own + git},
	{ImportPath: own + apk + "/cmd/transform", Module: own + apk},
	{ImportPath: own + apk + "/api/v1alpha1", Module: own + apk},
	{ImportPath: own + krmLibrary + "/pkg/krm", Module: own + krmLibrary},
	{ImportPath: own + krmLibrary + "/pkg/krm/fetch", Module: own + krmLibrary},
	{ImportPath: own + setters + "/setters", Module: own + setters},
}

// Each KRM function and each Transformer API gets a rule file, and the
// libraries' modules none: a rule file there would rule every package below
// it, reached or not.
func TestRulesFiles(t *testing.T) {
	files, err := rules(sample, reached)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		apk + "/api/v1alpha1/" + config, apk + "/cmd/transform/" + config,
		git + "/api/v1alpha1/" + config, git + "/cmd/transform/" + config,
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

// A KRM function allows the workspace only through the packages the KRM
// functions reach; a Transformer API only through those outside every KRM
// function's module, the libraries; and both deny Dagger.
func TestRulesContents(t *testing.T) {
	files, err := rules(sample, reached)
	if err != nil {
		t.Fatal(err)
	}

	const (
		denyDagger = "- action: deny\n  regexp: ^(dagger\\.io|dagger)/\n"
		denyOwn    = "- action: deny\n  regexp: ^github\\.com/khrisrichardson/khres/\n"
		allowAPK   = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
			"modules/alpinelinux/apk-tools/(api/v1alpha1|cmd/transform)$\n"
		allowGit = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
			"modules/git/git/(api/v1alpha1|cmd/transform|internal/transform)$\n"
		allowAPI = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
			"modules/git/git/api/v1alpha1$\n"
		allowSetters = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
			"modules/kptdev/krm-functions-catalog/pkg/setters$\n"
		allowLib = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
			"modules/kubernetes-sigs/kustomize/(pkg/krm|pkg/krm/fetch)$\n"
		allowLibs = allowSetters + allowLib
	)
	for file, want := range map[string]string{
		git + "/cmd/transform/" + config: "rules:\n" + denyOwn + allowAPK + allowGit + allowLibs +
			denyDagger,
		git + "/api/v1alpha1/" + config: "rules:\n" + denyOwn + allowAPI + allowLibs + denyDagger,
	} {
		_, rules, ok := strings.Cut(files[file], "rules:\n")
		if !ok || "rules:\n"+rules != want {
			t.Errorf("%s rules =\n%s\nwant\n%s", file, "rules:\n"+rules, want)
		}
	}
}

// A module's root package, when it is reached, is allowed along with those
// below it.
func TestRulesAllowARootPackage(t *testing.T) {
	files, err := rules(sample, append(slices.Clone(reached),
		golist.Package{ImportPath: own + krmLibrary, Module: own + krmLibrary}))
	if err != nil {
		t.Fatal(err)
	}

	const want = "- action: allow\n  regexp: ^github\\.com/khrisrichardson/khres/" +
		"modules/kubernetes-sigs/kustomize(/(pkg/krm|pkg/krm/fetch))?$\n"
	if !strings.Contains(files[git+"/api/v1alpha1/"+config], want) {
		t.Errorf("%s does not allow the library's root package:\n%s",
			git+"/api/v1alpha1/"+config, files[git+"/api/v1alpha1/"+config])
	}
}

// A package of a library's module that no KRM function reaches is not ruled:
// it may import the engine, and so Dagger.
func TestRulesLeaveAnUnreachedPackage(t *testing.T) {
	files, err := rules(sample, reached)
	if err != nil {
		t.Fatal(err)
	}

	dir := strings.TrimPrefix(kustomization, own)
	if got := denied(t, files, dir, []string{engineWorkspace, daggerCore}); len(got) > 0 {
		t.Errorf("%s may not import %q, though no KRM function reaches it", dir, got)
	}
}

// Once a KRM function imports that package, what it imports is reached too,
// and the Dagger it reaches is denied, to the function and to its Transformer
// API alike.
func TestRulesDenyDaggerToAReachedPackage(t *testing.T) {
	files, err := rules(sample, append(slices.Clone(reached),
		golist.Package{ImportPath: kustomization, Module: own + krmLibrary},
		golist.Package{ImportPath: engineWorkspace, Module: own + engine}))
	if err != nil {
		t.Fatal(err)
	}

	imports := []string{kustomization, engineWorkspace, daggerCore}
	for _, dir := range []string{git + "/cmd/transform", git + "/api/v1alpha1"} {
		if got := denied(t, files, dir, imports); !slices.Equal(got, []string{daggerCore}) {
			t.Errorf("%s importing %q: denied %q, want only %s", dir, imports, got, daggerCore)
		}
	}
}

// A Transformer API may import what its own module publishes, the packages of
// its pkg directory that a KRM function reaches, and not another function's.
func TestRulesAllowWhatTheModulePublishes(t *testing.T) {
	const published = own + git + "/pkg/repository"

	files, err := rules(sample, append(slices.Clone(reached),
		golist.Package{ImportPath: published, Module: own + git}))
	if err != nil {
		t.Fatal(err)
	}

	if got := denied(t, files, git+"/api/v1alpha1", []string{published}); len(got) > 0 {
		t.Errorf("a Transformer API may not import %s, which its module publishes", published)
	}

	if got := denied(t, files, apk+"/api/v1alpha1", []string{published}); len(got) != 1 {
		t.Errorf("a Transformer API may import %s, which another function's module publishes",
			published)
	}
}

// What a KRM function does not reach is denied to it, and a KRM function's
// own internal packages to a Transformer API.
func TestRulesDenyWhatIsNotReached(t *testing.T) {
	files, err := rules(sample, reached)
	if err != nil {
		t.Fatal(err)
	}

	if got := denied(t, files, git+"/cmd/transform", []string{kustomization}); len(got) != 1 {
		t.Errorf("a KRM function may import %s, which no KRM function reaches", kustomization)
	}

	internal := own + git + "/internal/transform"
	if got := denied(t, files, apk+"/api/v1alpha1", []string{internal}); len(got) != 1 {
		t.Errorf("a Transformer API may import %s, a KRM function's own", internal)
	}
}

// A KRM function that serves no config API gets its own rule file, and no
// Transformer API's.
func TestRulesOfAFunctionWithoutAnAPI(t *testing.T) {
	const format = "functions/format"

	files, err := rules(append(slices.Clone(sample),
		krmfunction.Function{Path: own + format, Module: format, Main: format}), reached)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := files[format+"/"+config]; !ok {
		t.Errorf("no rule file for the KRM function in %s", format)
	}

	if _, ok := files[config]; ok || len(files) != 5 {
		t.Errorf("rules() files = %q, want the sample's four and %s's",
			slices.Sorted(maps.Keys(files)), format)
	}
}

// listed lists a function's Transformer API only when it serves one.
func TestListed(t *testing.T) {
	if got := listed(&sample[0]); !slices.Equal(got,
		[]string{"./cmd/transform", "./api/v1alpha1/..."}) {
		t.Errorf("listed(git) = %q", got)
	}

	format := krmfunction.Function{Module: "f", Main: "f"}
	if got := listed(&format); !slices.Equal(got, []string{"./."}) {
		t.Errorf("listed(format) = %q", got)
	}
}

// Without a KRM function, there is no rule file to write.
func TestRulesWithoutFunctions(t *testing.T) {
	files, err := rules(nil, nil)
	if err != nil || len(files) > 0 {
		t.Errorf("rules(nil, nil) = %q, %v; want no files", files, err)
	}
}

// denied returns those of imports importvet denies to the package in dir,
// which imports them, directly or not: each that a rule file in dir, or in a
// directory above it, ends at deny for.
func denied(t *testing.T, files map[string]string, dir string, imports []string) []string {
	t.Helper()

	var out []string

	for _, imp := range imports {
		for file, contents := range files {
			ruled := pathpkg.Dir(file)
			if dir != ruled && !strings.HasPrefix(dir, ruled+"/") {
				continue
			}

			if verdict(t, contents, imp) == deny {
				out = append(out, imp)

				break
			}
		}
	}

	return out
}

// verdict returns the action of the last rule of contents that matches imp, or
// allow when none does, as importvet applies a rule file.
func verdict(t *testing.T, contents, imp string) string {
	t.Helper()

	action, current := allow, ""

	for line := range strings.Lines(contents) {
		line = strings.TrimSuffix(line, "\n")
		if a, ok := strings.CutPrefix(line, "- action: "); ok {
			current = a

			continue
		}

		if re, ok := strings.CutPrefix(line, "  regexp: "); ok {
			compiled, err := regexp.Compile(re)
			if err != nil {
				t.Fatal(err)
			}

			if compiled.MatchString(imp) {
				action = current
			}
		}
	}

	return action
}
