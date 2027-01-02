// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"strings"
	"testing"
	"time"
)

func TestByModule(t *testing.T) {
	got := byModule(map[string]int{
		"golangci-lint-validate, shard 1 of 4": 300,
		"golangci-lint-validate, shard 2 of 4": 240,
		"go-validate":                          500,
		"commits":                              60,
	})

	want := map[string]int{"golangci-lint-validate": 540, "go-validate": 500, "commits": 60}
	if !maps.Equal(got, want) {
		t.Errorf("byModule = %v, want %v", got, want)
	}
}

func TestByModuleUnsharded(t *testing.T) {
	jobs := map[string]int{"shard-validate": 10, "a, shard of 2": 20, "b, shard 1 of": 30}

	if got := byModule(jobs); !maps.Equal(got, jobs) {
		t.Errorf("byModule = %v, want the jobs unchanged, %v", got, jobs)
	}
}

func TestReconciledSummary(t *testing.T) {
	log := "  found 2 generators, in this order: a/b, c/d, in 1.2s\n" +
		"  a/b ran in 3s; its ownership check took 0s\n" +
		"a/b: changed nothing, in 3s\n" +
		"    a/b writes x, which c/d reads or is built from\n" +
		"c/d: changed 2 files, in 1m4s\n"

	got := reconciledSummary(95*time.Second+400*time.Millisecond, log)
	for _, want := range []string{
		"**Reconcile:** every file of the generators below is what they write, found in 1m35s.\n",
		"| Generator | Did | Took |\n| :--- | :--- | ---: |\n" +
			"| `c/d` | changed 2 files | 1m4s |\n| `a/b` | changed nothing | 3s |\n",
		"<details><summary>Log</summary>\n\n```text\n" + log + "```\n\n</details>\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("summary lacks %q:\n%s", want, got)
		}
	}
}

// A change that affects no generator is said to, and not that generated files are right.
func TestReconciledSummary_None(t *testing.T) {
	got := reconciledSummary(time.Second, "reconciled in no pass\n")

	want := "**Reconcile:** the change affects no generator, so none ran, found in 1s.\n"
	if !strings.HasPrefix(got, want) || strings.Contains(got, "| Generator") {
		t.Errorf("summary = %q; want it to begin %q, with no table", got, want)
	}
}
