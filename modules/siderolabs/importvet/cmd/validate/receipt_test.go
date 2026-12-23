// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// deniedFile is the file of the denials the tests plant.
const deniedFile = "a/x.go"

// denyMessage is the message of the denial the tests plant.
const denyMessage = `import "os/exec" is denied by config a/.importvet.yaml`

// A package and its test variant report the same denial once, at its file
// relative to the workspace root, and so is the rule file its message names.
func TestParseDenials(t *testing.T) {
	const diagnostics = `{"importvet": [` +
		`{"posn": "/mnt/a/x/x.go:4:2", ` +
		`"message": "import \"os/exec\" is denied by config /mnt/a/.importvet.yaml"}]}`

	out := `{"m/a/x": ` + diagnostics + `, "m/a/x [m/a/x.test]": ` + diagnostics + `}`

	got, err := parseDenials(gomodule.GoModule{Path: "a"}, out)
	if err != nil {
		t.Fatal(err)
	}

	want := []denial{{file: "a/x/x.go", line: 4, column: 2, message: denyMessage}}
	if !slices.Equal(got, want) {
		t.Errorf("parseDenials() = %v, want %v", got, want)
	}
}

// An analyzer that failed, output that does not read, and a position that does
// not parse are a run that could not run, never a pass.
func TestParseDenialsRefuses(t *testing.T) {
	for name, out := range map[string]string{
		"analyzer error": `{"m/a": {"importvet": {"error": "load failed"}}}`,
		"not json":       `denied`,
		"bad position":   `{"m/a": {"importvet": [{"posn": "x.go", "message": "m"}]}}`,
	} {
		if _, err := parseDenials(gomodule.GoModule{Path: "a"}, out); err == nil {
			t.Errorf("%s: parseDenials() passed", name)
		}
	}

	// The analyzer's own error is why it could not run.
	const failed = `{"m/a": {"importvet": {"error": "load failed"}}}`

	_, err := parseDenials(gomodule.GoModule{Path: "a"}, failed)
	if err == nil || !strings.Contains(err.Error(), "m/a: load failed") {
		t.Errorf("parseDenials() = %v, want the analyzer's error", err)
	}
}

// A file the checker names relative to the module, or absolute under the
// mount, is relative to the workspace root.
func TestWorkspaceFile(t *testing.T) {
	m := gomodule.GoModule{Path: "a"}
	for file, want := range map[string]string{"x.go": deniedFile, mount + "/b/y.go": "b/y.go"} {
		if got := workspaceFile(m, file); got != want {
			t.Errorf("workspaceFile(%q) = %q, want %q", file, got, want)
		}
	}
}

// The rule files and modules are what importvet examined; each denial and each
// rule file in no module is a finding; nothing examined could not run.
func TestJudge(t *testing.T) {
	const docs = "docs/.importvet.yaml"

	later := denial{file: deniedFile, line: 9, column: 2, message: denyMessage}
	earlier := denial{file: deniedFile, line: 4, column: 2, message: denyMessage}

	for _, c := range []struct {
		name       string
		examined   []string
		denied     []denial
		ungoverned []string
		want       outcome.Outcome
		lines      []int
	}{
		{"clean", []string{"a/.importvet.yaml", "a"}, nil, nil, outcome.Clean, nil},
		{
			"denials, in line order",
			[]string{"a"},
			[]denial{later, earlier},
			nil,
			outcome.Findings,
			[]int{4, 9},
		},
		{
			"a rule file in no module",
			[]string{docs},
			nil,
			[]string{docs},
			outcome.Findings, nil,
		},
		{"nothing examined", nil, nil, nil, outcome.CouldNotRun, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := outcome.NewRun("importvet", "v0.1.0")
			outcome.Given(run, outcome.KindFile, c.examined...)
			judge(run, c.denied, c.ungoverned)

			if got := outcome.Of(run); got != c.want {
				t.Errorf("outcome = %v, want %v", got, c.want)
			}

			if want := len(c.denied) + len(c.ungoverned); len(run.Results) != want {
				t.Fatalf("results = %d, want %d", len(run.Results), want)
			}

			lines := make([]int, 0, len(c.lines))
			for _, r := range run.Results[:len(c.denied)] {
				lines = append(lines, *r.Locations[0].PhysicalLocation.Region.StartLine)
			}

			if len(c.lines) > 0 && !slices.Equal(lines, c.lines) {
				t.Errorf("lines = %v, want %v", lines, c.lines)
			}
		})
	}
}
