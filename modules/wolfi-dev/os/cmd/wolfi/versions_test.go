// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"

	"chainguard.dev/apko/pkg/apk/apk"
)

// indexOf returns an index of packages, each a name and a version.
func indexOf(packages ...[2]string) apk.NamedIndex {
	index := &apk.APKIndex{}
	for _, p := range packages {
		index.Packages = append(index.Packages, &apk.Package{Name: p[0], Version: p[1]})
	}

	repository := &apk.Repository{URI: "https://packages.example/os/x"}

	return apk.NewNamedRepositoryWithIndex("", repository.WithIndex(index))
}

// A version counts when every architecture has it, in any of its repositories.
func TestVersionsIn(t *testing.T) {
	got, err := versionsIn([]string{toolName, libName, glibcName}, [][]apk.NamedIndex{
		{
			indexOf([2]string{toolName, toolNew}, [2]string{toolName, toolOld}),
			indexOf([2]string{libName, libOld}),
		},
		{
			indexOf([2]string{toolName, toolOld}, [2]string{libName, libNew},
				[2]string{toolName, toolNew}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{pin(toolName, toolOld), pin(toolName, toolNew)}
	if !slices.Equal(got, want) {
		t.Errorf("versionsIn = %v, want %v", got, want)
	}
}

func TestVersionsInRefusesNoIndex(t *testing.T) {
	full := []apk.NamedIndex{indexOf([2]string{toolName, toolNew})}

	for name, second := range map[string][]apk.NamedIndex{
		"no repository": {}, "no index": {nil}, "an empty index": {indexOf()},
	} {
		if got, err := versionsIn([]string{toolName}, [][]apk.NamedIndex{full, second}); err == nil {
			t.Errorf("%s: versionsIn = %v, want an error", name, got)
		}
	}
}
