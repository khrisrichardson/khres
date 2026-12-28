// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package stability_test

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/checks/stability"
)

// The packages of graph, by import path.
const (
	core   = "r/core"
	helper = "r/helper"
	x      = "r/x"
	y      = "r/y"
)

// graph has one violation: core, depended on by x and y, imports helper,
// which depends on more than depends on it.
var graph = []stability.Package{
	{Path: x, Imports: []string{core, "fmt"}},
	{Path: y, Imports: []string{core, core}},
	{Path: core, Imports: []string{helper, "strings"}, Interfaces: 1, Types: 2},
	{Path: helper, Imports: []string{x, y}},
}

func TestAnalyze(t *testing.T) {
	got := stability.Analyze(graph)

	want := stability.Report{
		Packages: []stability.Measure{
			{
				Path: core, Afferent: 2, Efferent: 1,
				Instability: 0.333, Abstractness: 0.5, Distance: 0.167,
			},
			{
				Path: helper, Afferent: 1, Efferent: 2,
				Instability: 0.667, Abstractness: 0, Distance: 0.333,
			},
			{Path: x, Afferent: 1, Efferent: 1, Instability: 0.5, Abstractness: 0, Distance: 0.5},
			{Path: y, Afferent: 1, Efferent: 1, Instability: 0.5, Abstractness: 0, Distance: 0.5},
		},
		Violations: []stability.Violation{
			{Path: core, Instability: 0.333, DependsOn: helper, DependencyInstability: 0.667},
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Analyze() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestAnalyzeNoViolations(t *testing.T) {
	// A chain that points toward stability: each package depends on a more
	// stable one.
	got := stability.Analyze([]stability.Package{
		{Path: "r/cmd", Imports: []string{"r/service"}},
		{Path: "r/service", Imports: []string{"r/model"}},
		{Path: "r/model"},
	})

	if len(got.Violations) != 0 {
		t.Errorf("Analyze().Violations = %+v, want none", got.Violations)
	}
}

func TestJSON(t *testing.T) {
	b, err := stability.Analyze(nil).JSON()
	if err != nil {
		t.Fatal(err)
	}

	if want := "{\n  \"packages\": [],\n  \"violations\": []\n}\n"; string(b) != want {
		t.Errorf("JSON() = %q, want %q", b, want)
	}
}

func TestLoad(t *testing.T) {
	fsys := fstest.MapFS{
		"r/core/core.go": {Data: []byte("package core\n\n" +
			"type (\n\tStore interface{ Get() }\n\tmemory struct{}\n)\n\ntype ID string\n")},
		"r/x/x.go": {Data: []byte("package x\n\nimport \"r/core\"\n\nvar _ core.ID\n")},
	}
	list := `{"ImportPath":"r/core","Dir":"r/core","GoFiles":["core.go"]}
{"ImportPath":"r/x","Dir":"r/x","GoFiles":["x.go"],"Imports":["r/core"]}`

	open := func(name string) (io.ReadCloser, error) { return fsys.Open(name) }

	got, err := stability.Load(strings.NewReader(list), open)
	if err != nil {
		t.Fatal(err)
	}

	want := []stability.Package{
		{Path: core, Interfaces: 1, Types: 3},
		{Path: x, Imports: []string{core}},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadErrors(t *testing.T) {
	open := func(name string) (io.ReadCloser, error) { return fstest.MapFS{}.Open(name) }

	missing := `{"ImportPath":"r/a","Dir":"r/a","GoFiles":["a.go"]}`
	if _, err := stability.Load(strings.NewReader(missing), open); err == nil {
		t.Error("Load() with a missing file = nil error, want one")
	}

	if _, err := stability.Load(strings.NewReader(`{`), open); err == nil {
		t.Error("Load() with malformed JSON = nil error, want one")
	}
}
