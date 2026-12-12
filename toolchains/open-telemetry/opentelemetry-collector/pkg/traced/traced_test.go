// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package traced

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The span names and IDs the tests repeat.
const (
	cli       = "dagger"
	hostDir   = "Host.directory"
	artifacts = "Workspace.artifacts"
	root      = "root"
	wrap      = "wrap"
)

// Overlapping intervals count once; disjoint ones add up.
func TestCovered(t *testing.T) {
	for _, tc := range []struct {
		name      string
		intervals []interval
		want      time.Duration
	}{
		{"none", nil, 0},
		{"one", []interval{{10, 20}}, 10},
		{"overlapping", []interval{{10, 20}, {15, 30}}, 20},
		{"nested", []interval{{10, 40}, {15, 20}}, 30},
		{"disjoint", []interval{{30, 40}, {10, 20}}, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := covered(tc.intervals); got != tc.want {
				t.Errorf("covered(%v) = %d, want %d", tc.intervals, got, tc.want)
			}
		})
	}
}

// The gaps are what no interval covers within the span, children that run
// past its end included.
func TestUncovered(t *testing.T) {
	for _, tc := range []struct {
		name      string
		intervals []interval
		want      []interval
	}{
		{"no children", nil, []interval{{0, 100}}},
		{"middle", []interval{{20, 40}, {30, 60}}, []interval{{0, 20}, {60, 100}}},
		{"all", []interval{{0, 50}, {50, 100}}, nil},
		{"past the end", []interval{{90, 120}}, []interval{{0, 90}}},
		{"unsorted", []interval{{70, 80}, {10, 20}}, []interval{{0, 10}, {20, 70}, {80, 100}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := uncovered(interval{0, 100}, tc.intervals); !slices.Equal(got, tc.want) {
				t.Errorf("uncovered = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSpanName(t *testing.T) {
	for name, want := range map[string]string{
		hostDir:                              hostDir,
		"Host.directory(path: \"/x\")":       "Host.directory",
		"uploading /home/someone/checkout":   "uploading",
		"withExec sh -c 'echo $TOKEN'":       "withExec",
		"dag://?module=go-sdk&name=generate": "dag://?module=go-sdk&name=generate",
	} {
		if got := spanName(name); got != want {
			t.Errorf("spanName(%q) = %q, want %q", name, got, want)
		}
	}
}

// A second copy of a span, which the CLI sends as it ends, replaces the first,
// and only the cache outcome is read of its attributes.
func TestReadSpans(t *testing.T) {
	const file = `{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","name":"dagger call x","startTimeUnixNano":"0","endTimeUnixNano":"50"},` +
		`{"spanId":"a","parentSpanId":"r","name":"Host.directory(path: \"/x\")",` +
		`"startTimeUnixNano":"10","endTimeUnixNano":"20",` +
		`"attributes":[{"key":"dagger.io/cache.outcome","value":{"stringValue":"hit"}}]}]}]}]}
{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","name":"dagger call x","startTimeUnixNano":"0","endTimeUnixNano":"100"}]}]}]}
`
	spans, err := Read(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	want := []Span{
		{ID: "a", Parent: "r", Name: hostDir, Start: 10, End: 20, Outcome: "hit"},
		{ID: "r", Name: cli, Start: 0, End: 100},
	}
	if !slices.Equal(spans, want) {
		t.Errorf("Read = %+v, want %+v", spans, want)
	}
}

// A wrapper's time goes to the child it waits on, and a step that runs with
// no child keeps its own.
func TestSummarize(t *testing.T) {
	const s = int64(time.Second)
	got := Summarize("reconcile", []Span{
		{ID: root, Name: cli, Start: 0, End: 100 * s},
		{ID: wrap, Parent: root, Name: "Generator.sync", Start: 0, End: 60 * s},
		{ID: "plan", Parent: wrap, Name: artifacts, Start: 0, End: 40 * s},
		{
			ID: "read", Parent: wrap, Name: hostDir, Start: 40 * s, End: 50 * s,
			Outcome: outcomeRan,
		},
		{
			ID: "read2", Parent: wrap, Name: hostDir, Start: 45 * s, End: 60 * s,
			Outcome: outcomeHit,
		},
		{
			ID: "hit", Parent: root, Name: "Container.withExec", Start: 60 * s, End: 61 * s,
			Outcome: outcomeHit,
		},
	})
	if got.Seconds != 100 || got.Hit != 2 || got.Ran != 1 {
		t.Errorf("seconds, hit, ran = %v, %d, %d, want 100, 2, 1", got.Seconds, got.Hit, got.Ran)
	}
	want := []Name{
		{artifacts, 1, 40},
		{cli, 1, 39},
		{hostDir, 2, 20},
		{"Container.withExec", 1, 1},
		{"Generator.sync", 1, 0},
	}
	if !slices.Equal(got.Top, want) {
		t.Errorf("top = %+v, want %+v", got.Top, want)
	}
	const row = "| `reconcile` | 1m40s | 66% | `Workspace.artifacts` 40s, `dagger` 39s, " +
		"`Host.directory` 20s, `Container.withExec` 1s |"
	if got.Row != row {
		t.Errorf("row = %q, want %q", got.Row, row)
	}
}

// A process that runs the whole job while its calls are traced under another
// parent is left out; the call's own time and its work's stay.
func TestSummarizeWholeJob(t *testing.T) {
	const s = int64(time.Second)
	got := Summarize("reconcile", []Span{
		{ID: root, Name: cli, Start: 0, End: 100 * s},
		{ID: "call", Parent: root, Name: "Transform.reconciled", Start: 1 * s, End: 100 * s},
		{ID: "proc", Parent: root, Name: "exec.processRun", Start: 1 * s, End: 100 * s},
		{ID: "work", Parent: "call", Name: artifacts, Start: 10 * s, End: 30 * s},
	})
	want := []Name{
		{"Transform.reconciled", 1, 79},
		{artifacts, 1, 20},
		{cli, 1, 1},
	}
	if !slices.Equal(got.Top, want) {
		t.Errorf("top = %+v, want %+v", got.Top, want)
	}
}

// A job with no spans has a row with no names and no share cached.
func TestSummarizeEmpty(t *testing.T) {
	got := Summarize("plan", nil)
	if got.Row != "| `plan` | 0s | - |  |" {
		t.Errorf("row = %q", got.Row)
	}
}
