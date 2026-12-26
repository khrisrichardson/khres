// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"go/build"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// contextsOf returns the builds of printed, each as go list prints it.
func contextsOf(t *testing.T, printed ...string) []build.Context {
	t.Helper()

	builds := make([]build.Context, 0, len(printed))

	for _, p := range printed {
		b, err := contextOf(p)
		if err != nil {
			t.Fatal(err)
		}

		builds = append(builds, b)
	}

	return builds
}

// Each line of what go list prints is the field of the build it stands for, and
// anything else is no build.
func TestContextOf(t *testing.T) {
	want := build.Context{
		GOOS: "linux", GOARCH: "amd64", Compiler: "gc", CgoEnabled: true,
		BuildTags: []string{}, ToolTags: []string{"goexperiment.jsonv2", "amd64.v1", "race"},
		ReleaseTags: []string{"go1.1", "go1.27"},
	}
	if got := contextsOf(t, raceContext)[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("contextOf = %+v, want %+v", got, want)
	}

	for _, printed := range []string{
		"", "linux\n", raceContext + "more\n", strings.Replace(raceContext, "true", "", 1),
	} {
		if _, err := contextOf(printed); err == nil {
			t.Errorf("contextOf(%q) fails with no error", printed)
		}
	}
}

// A build is a platform, tags, or both in either order, and anything else is an error
// that says what one is.
func TestDeclaredBuilds(t *testing.T) {
	const onWindows, integration, both, turned = "windows/amd64", "-tags=integration",
		"darwin/arm64 -tags=a,b", "-tags=c  linux/arm64"

	got, err := declaredBuilds([]string{onWindows, integration, both, turned})
	want := []declaredBuild{
		{name: onWindows, goos: "windows", goarch: "amd64"},
		{name: integration, flags: []string{integration}},
		{name: both, goos: "darwin", goarch: "arm64", flags: []string{"-tags=a,b"}},
		{name: turned, goos: "linux", goarch: "arm64", flags: []string{"-tags=c"}},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("declaredBuilds = %+v, %v, want %+v", got, err, want)
	}

	for _, name := range []string{
		"", " ", "windows", "windows/", "/amd64", "/amd64 -tags=a", "-tags=", "integration", "-race",
		"windows/amd64 linux/arm64", "-tags=a -tags=b", "windows/amd64 integration",
	} {
		if _, err := declaredBuilds([]string{name}); err == nil ||
			!strings.Contains(err.Error(), "want a platform") {
			t.Errorf("declaredBuilds(%q) = %v, want an error that says what a build is", name, err)
		}
	}
}

// go vet runs once in each module with such a file, for each package with one.
func TestVettings(t *testing.T) {
	modules := moduleIgnores{".": nil, "m": nil}
	b := declaredBuild{name: "windows/amd64"}

	got, err := vettings(b, []string{"a/x.go", "a/y.go", "m/x.go", "x.go", "m/b/c/x.go"}, modules)
	want := []vetting{
		{build: b, module: ".", packages: []string{"./a", "./."}},
		{build: b, module: "m", packages: []string{"./.", "./b/c"}},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("vettings = %+v, %v, want %+v", got, err, want)
	}
}

// What go vet prints of a file is a finding there, whether it is vet's or the
// compiler's. A run that fails with none, or for want of a module, could not run.
func TestVetJudged(t *testing.T) {
	const proxy = "file:///modules"

	v := vetting{build: declaredBuild{name: "-tags=integration"}, module: "m"}

	got, err := v.judged(1, `example.com/v/a
a/a.go:5:24: fmt.Printf format %d has arg "x" of wrong type string
# example.com/v/b
# [example.com/v/b]
vet: b/b_test.go:7: undefined: undefined
/go/pkg/mod/example.com/c@v1.0.0/c.go:1:2: broken
`, proxy)
	want := []finding{
		{file: "m/a/a.go", line: 5, message: "go vet for -tags=integration: " +
			`fmt.Printf format %d has arg "x" of wrong type string`},
		{file: "m/b/b_test.go", line: 7, message: "go vet for -tags=integration: undefined: undefined"},
		{
			file: "/go/pkg/mod/example.com/c@v1.0.0/c.go", line: 1,
			message: "go vet for -tags=integration: broken",
		},
	}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("judged = %+v, %v, want %+v", got, err, want)
	}

	if got, err := v.judged(0, "example.com/v/a\n", proxy); err != nil || len(got) > 0 {
		t.Errorf("judged = %+v, %v for a run that passed", got, err)
	}

	for _, printed := range []string{
		"", "go: cannot find main module\n",
		"a/a.go:3:8: undefined: x\na/a.go:4:8: example.com/d@v1.0.0: reading " +
			proxy + "/example.com/d: no\n",
	} {
		if got, err := v.judged(1, printed, proxy); err == nil {
			t.Errorf("judged(%q) = %+v, want an error", printed, got)
		}
	}
}
