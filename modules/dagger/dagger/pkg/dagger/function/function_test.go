// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package function

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

func TestModule(t *testing.T) {
	if got := (Function{Name: "a-b/c/d"}).Module(); got != "a-b" {
		t.Errorf("Module() = %q, want a-b", got)
	}
}

// TestWithSkipped checks that what the workspace skips is listed: a skipped
// check among the checks, in order, a skipped generator among the generators
// and its stale check among the checks, and nothing for a skipped path below a
// function, nor twice for one Dagger lists anyway.
func TestWithSkipped(t *testing.T) {
	lint := Function{Name: "a-validate/lint", Summary: "Lint fails."}
	listed := []Function{lint, lint}
	skipped := []skip.Function{
		{
			Module: "b-validate", Name: "clusters", Action: Check,
			Description: "\nClusters fails when a cluster breaks.\n\nMore.",
		},
		{Module: "b-transform", Name: "render", Action: Generate, Description: "Render writes."},
		{Module: "b-validate", Name: "clusters/one", Action: Check, Description: "Clusters fails."},
	}

	got := withSkipped(listed, skipped, Check)
	want := []Function{
		lint,
		{Name: "b-transform/render/stale"},
		{Name: "b-validate/clusters", Summary: "Clusters fails when a cluster breaks."},
	}

	if !slices.Equal(got, want) {
		t.Errorf("withSkipped(checks) = %v, want %v", got, want)
	}

	want = []Function{{Name: "b-transform/render", Summary: "Render writes."}}
	if got := withSkipped(nil, skipped, Generate); !slices.Equal(got, want) {
		t.Errorf("withSkipped(generators) = %v, want %v", got, want)
	}
}

// TestDeclarations checks that a function is found where the module's main
// object, or the one type that has it, declares it, and only there.
func TestDeclarations(t *testing.T) {
	const file = "m/main.go"

	d := NewDeclarations(tree.Files{
		file: "package main\n\ntype MyMod struct{}\n\nfunc (*MyMod) LintAll() {}\n\n" +
			"func (Item) Check() {}\n\nfunc (*Item) Both() {}\n\nfunc (Other) Both() {}\n\nfunc Free() {}\n",
		"m/main_test.go": "package main\n\nfunc (*MyMod) Tested() {}\n",
		"m/x.gen.go":     "package main\n\nfunc (*MyMod) Generated() {}\n",
		"m/sub/sub.go":   "package sub\n\nfunc (*MyMod) Below() {}\n",
		"main.go":        "package main\n\nfunc (*Root) Top() {}\n",
		"bad/main.go":    "package",
	}, map[string]string{"my-mod": "m", "bad": "bad", "root": "."})

	for function, want := range map[string]Location{
		"my-mod/lint-all":    {File: file, Line: 5, receiver: "MyMod"},
		"my-mod/items/check": {File: file, Line: 7, receiver: "Item"},
		"root/top":           {File: "main.go", Line: 3, receiver: "Root"},
		"my-mod/check":       {}, // of Item, not of the main object
		"my-mod/items/both":  {}, // of two types
		"my-mod/free":        {},
		"my-mod/tested":      {},
		"my-mod/generated":   {},
		"my-mod/below":       {},
		"elsewhere/lint":     {},
		"my-mod":             {},
	} {
		got, ok, err := d.Of(t.Context(), function)
		if err != nil || got != want || ok != (want != Location{}) {
			t.Errorf("Of(%s) = %v, %v, %v; want %v", function, got, ok, err, want)
		}
	}

	_, _, err := d.Of(t.Context(), "bad/lint")
	if err == nil || !strings.Contains(err.Error(), "parse bad/main.go") {
		t.Errorf("Of() in a module that does not parse = %v", err)
	}
}
