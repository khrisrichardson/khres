// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"reflect"
	"testing"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

func TestDescribe(t *testing.T) {
	tests := []struct {
		repo, pkg, name, project string
		want                     Tool
	}{
		{
			repo: widgetRepo, pkg: widgetPkg, project: "modules/example/widget",
			want: Tool{
				Name: widget, Type: "Widget", Bin: widget,
				Repo: "https://github.com/example/widget",
				Dir:  "modules/example/widget/cmd/widget",

				Project: "modules/example/widget",
				Title:   "example/widget",
			},
		},
		{
			repo: "https://github.com/example/rooted.git", pkg: ".", name: rooted,
			project: "modules/example/rooted",
			want: Tool{
				Name: rooted, Type: "Rooted", Bin: rooted,
				Repo: "https://github.com/example/rooted",
				Dir:  "modules/example/rooted/cmd/rooted",

				Project: "modules/example/rooted",
				Title:   "example/rooted",
			},
		},
		{
			repo: "github.com/example/multi-word", pkg: "./cmd/multi-word",
			project: "modules/example/multi-word",
			want: Tool{
				Name: multiWord, Type: "MultiWord", Bin: multiWord,
				Repo: "https://github.com/example/multi-word",
				Dir:  "modules/example/multi-word/cmd/multi-word",

				Project: "modules/example/multi-word",
				Title:   "example/multi-word",
			},
		},
	}
	for _, tt := range tests {
		got, err := Describe(tt.repo, tt.pkg, tt.name, tt.project)
		if err != nil {
			t.Errorf("Describe(%q, %q): %v", tt.repo, tt.pkg, err)

			continue
		}

		if !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("Describe(%q, %q) = %+v, want %+v", tt.repo, tt.pkg, *got, tt.want)
		}
	}
}

func TestDescribeRejects(t *testing.T) {
	const project = "modules/example/widget"
	for _, tt := range []struct{ repo, pkg, name, project, why string }{
		{"github.com/widget", widgetPkg, "", project, "repo without owner"},
		{widgetRepo, "../cmd", "", project, "pkg outside the repository"},
		{widgetRepo, "/cmd", "", project, "absolute pkg"},
		{widgetRepo, ".", "", project, "root pkg without a name"},
		{widgetRepo, "cmd/Wid_GET", "", project, "name that is not a module name"},
		{widgetRepo, widgetPkg, "", ".", "project at the repository root"},
		{widgetRepo, widgetPkg, "", "../widget", "project outside the repository"},
		{widgetRepo, widgetPkg, "", "/widget", "absolute project"},
	} {
		if _, err := Describe(tt.repo, tt.pkg, tt.name, tt.project); err == nil {
			t.Errorf("describe accepted %s: %q %q", tt.why, tt.repo, tt.pkg)
		}
	}
}

func TestFrameworkGenerator(t *testing.T) {
	for framework, want := range map[string]string{
		record.Cobra:   "cobra-generate",
		record.Kingpin: "kingpin-generate",
		record.Kong:    "kong-generate",
	} {
		if g, err := FrameworkGenerator(framework, 3, false); err != nil || g != want {
			t.Errorf("%s = %+v, %v; want %s", framework, g, err, want)
		}
	}

	if g, err := FrameworkGenerator(record.Flag, 0, true); err != nil || g != "" {
		t.Errorf("flag = %+v, %v", g, err)
	}

	for _, bad := range []struct {
		framework string
		depth     int
		silent    bool
	}{
		{"urfave", 3, false},
		{record.Cobra, 0, false},
		{record.Cobra, 3, true},
	} {
		if _, err := FrameworkGenerator(bad.framework, bad.depth, bad.silent); err == nil {
			t.Errorf("frameworkGenerator accepted %+v", bad)
		}
	}
}

// An npm CLI's executable is its package's name, less any scope.
func TestNpmBin(t *testing.T) {
	for name, want := range map[string]string{widget: widget, "@example/widget": widget} {
		if got := NpmBin(name); got != want {
			t.Errorf("NpmBin(%q) = %q, want %q", name, got, want)
		}
	}
}
