// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package traced

import (
	"reflect"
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
	withExec  = "Container.withExec"
	execRun   = "exec.run"
	post      = "POST"
	postID    = "post"
	fnID      = "fn"
	callID    = "call"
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

// A second copy of a span, which the CLI sends as it ends, replaces the first;
// of its attributes only the cache outcome and the CPU time are read, the
// time's numbers spelled as strings or not; and its links are counted, the
// times a link says its span waited read, and a link of another purpose not.
func TestReadSpans(t *testing.T) {
	const file = `{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","name":"dagger call x","startTimeUnixNano":"0","endTimeUnixNano":"50"},` +
		`{"spanId":"a","parentSpanId":"r","name":"Host.directory(path: \"/x\")",` +
		`"startTimeUnixNano":"10","endTimeUnixNano":"20",` +
		`"attributes":[{"key":"dagger.io/cache.outcome","value":{"stringValue":"hit"}}]},` +
		`{"spanId":"e","parentSpanId":"r","name":"exec.run",` +
		`"startTimeUnixNano":"20","endTimeUnixNano":"40","links":[{"spanId":"a","attributes":[` +
		`{"key":"dagger.io/link.purpose","value":{"stringValue":"wait"}},` +
		`{"key":"wcprof.wait.start_unix_ns","value":{"stringValue":"21"}},` +
		`{"key":"wcprof.wait.end_unix_ns","value":{"stringValue":"30"}}]},` +
		`{"spanId":"a","attributes":[` +
		`{"key":"dagger.io/link.purpose","value":{"stringValue":"cause"}}]}],` +
		`"attributes":[{"key":"wcprof.usage.exec_cgroup.cpu_user_us","value":{"intValue":"3"}},` +
		`{"key":"wcprof.usage.exec_cgroup.cpu_system_us","value":{"intValue":2}}]}]}]}]}
{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","name":"dagger call x","startTimeUnixNano":"0","endTimeUnixNano":"100"}]}]}]}
`

	spans, err := Read(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}

	want := []Span{
		{ID: "a", Parent: "r", Name: hostDir, Start: 10, End: 20, Outcome: "hit"},
		{
			ID: "e", Parent: "r", Name: execRun, Start: 20, End: 40,
			Metered: true, CPU: 5 * int64(time.Microsecond), Links: 2,
			Waits: []Wait{{21, 30}},
		},
		{ID: "r", Name: cli, Start: 0, End: 100},
	}
	if !reflect.DeepEqual(spans, want) {
		t.Errorf("Read = %+v, want %+v", spans, want)
	}
}

// Read takes a span and a wait that end before they start to have taken no
// time, so a summary counts none for them.
func TestReadSpansEndBeforeStart(t *testing.T) {
	const file = `{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","name":"dagger call x","startTimeUnixNano":"9","endTimeUnixNano":"5",` +
		`"links":[{"attributes":[` +
		`{"key":"dagger.io/link.purpose","value":{"stringValue":"wait"}},` +
		`{"key":"wcprof.wait.start_unix_ns","value":{"stringValue":"8"}},` +
		`{"key":"wcprof.wait.end_unix_ns","value":{"stringValue":"6"}}]}]}]}]}]}`

	spans, err := Read(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}

	want := []Span{{ID: "r", Name: cli, Start: 9, End: 9, Links: 1, Waits: []Wait{{8, 8}}}}
	if !reflect.DeepEqual(spans, want) {
		t.Errorf("Read = %+v, want %+v", spans, want)
	}

	if got := Summarize("job", spans); got.Seconds != 0 || len(got.Top) != 0 {
		t.Errorf("Summarize = %+v, want no time", got)
	}
}

// Read refuses a time before the epoch, which OTLP cannot state.
func TestReadSpansBeforeEpoch(t *testing.T) {
	const file = `{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","startTimeUnixNano":"-1","endTimeUnixNano":"5"}]}]}]}`

	if spans, err := Read(strings.NewReader(file)); err == nil {
		t.Errorf("Read = %+v, want an error", spans)
	}
}

// A wrapper's time goes to the child it waits on, and a step that runs with
// no child keeps its own; a name with no time of its own is left out.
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
			ID: "hit", Parent: root, Name: withExec, Start: 60 * s, End: 61 * s,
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
		{withExec, 1, 1},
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

// A span with no children that links to another waits on its work, so has
// no time of its own; one with children keeps the time that none of them
// covers and that its links do not say it waited.
func TestSummarizeWaits(t *testing.T) {
	const s = int64(time.Second)

	got := Summarize("check", []Span{
		{ID: root, Name: cli, Start: 0, End: 30 * s},
		{ID: "wait", Parent: root, Name: "resume", Start: 0, End: 30 * s, Links: 1},
		{
			ID: postID, Parent: root, Name: post, Start: 0, End: 10 * s, Links: 1,
			Waits: []Wait{{5 * s, 9 * s}},
		},
		{ID: "work", Parent: postID, Name: artifacts, Start: 0, End: 5 * s},
	})

	want := []Name{
		{artifacts, 1, 5},
		{post, 1, 1},
	}
	if !slices.Equal(got.Top, want) {
		t.Errorf("top = %+v, want %+v", got.Top, want)
	}
}

// A span with no children that a span of the same name and parent covers,
// one with children, marks that call's cache outcome rather than doing work,
// so has no time of its own, though its outcome counts; one that is not
// covered keeps its time.
func TestSummarizeMarks(t *testing.T) {
	const s = int64(time.Second)

	const run = "Check.__run"

	got := Summarize("check", []Span{
		{ID: root, Name: cli, Start: 0, End: 30 * s},
		{ID: "call", Parent: root, Name: run, Start: 1 * s, End: 21 * s},
		{ID: "mark", Parent: root, Name: run, Start: 1 * s, End: 21 * s, Outcome: outcomeRan},
		{ID: "work", Parent: "call", Name: withExec, Start: 1 * s, End: 21 * s},
		{ID: "late", Parent: root, Name: run, Start: 25 * s, End: 30 * s},
	})

	want := []Name{
		{withExec, 1, 20},
		{run, 2, 5},
		{cli, 1, 5},
	}
	if !slices.Equal(got.Top, want) {
		t.Errorf("top = %+v, want %+v", got.Top, want)
	}

	if got.Ran != 1 {
		t.Errorf("ran = %d, want 1: a mark's outcome counts", got.Ran)
	}
}

// A process's time is at most the CPU time it used, listed under the call
// that ran it: the call above the one that made it, or, for a module
// function's own process, the function, behind the module that serves it.
func TestSummarizeProcesses(t *testing.T) {
	const s = int64(time.Second)

	got := Summarize("check", []Span{
		{ID: root, Name: cli, Start: 0, End: 100 * s},
		// A module function's process, which waits on its calls.
		{ID: fnID, Parent: root, Name: "importvet:Importvet.run", Start: 0, End: 100 * s},
		{ID: callID, Parent: fnID, Name: callID, Start: 0, End: 100 * s},
		{ID: "made", Parent: callID, Name: withExec, Start: 0, End: 100 * s},
		{
			ID: "run", Parent: "made", Name: execRun, Start: 0, End: 100 * s,
			Metered: true, CPU: 1 * s,
		},
		{ID: "proc", Parent: "run", Name: "exec.processRun", Start: 0, End: 100 * s},
		// A tool the function runs, which works.
		{ID: postID, Parent: fnID, Name: post, Start: 10 * s, End: 20 * s},
		{ID: "tool", Parent: postID, Name: withExec, Start: 10 * s, End: 20 * s},
		{
			ID: "toolrun", Parent: "tool", Name: execRun, Start: 10 * s, End: 20 * s,
			Metered: true, CPU: 30 * s,
		},
	})

	want := []Name{
		{execPrefix + "Importvet.run", 2, 11},
	}
	if !slices.Equal(got.Top, want) {
		t.Errorf("top = %+v, want %+v", got.Top, want)
	}
}

// Gaps longer than the limit are each cut by the same share.
func TestAtMost(t *testing.T) {
	gaps := []interval{{0, 10}, {20, 50}}
	if got := atMost(gaps, 80); !slices.Equal(got, gaps) {
		t.Errorf("atMost(80) = %v, want %v", got, gaps)
	}

	want := []interval{{0, 5}, {20, 35}}
	if got := atMost(gaps, 20); !slices.Equal(got, want) {
		t.Errorf("atMost(20) = %v, want %v", got, want)
	}
}

// A job with no spans has a row with no names and no share cached.
func TestSummarizeEmpty(t *testing.T) {
	got := Summarize("plan", nil)
	if got.Row != "| `plan` | 0s | - |  |" {
		t.Errorf("row = %q", got.Row)
	}
}

// A file may name a span its own parent, or two each other's: a summary of it ends, and
// lists a process below them by no call.
func TestSummarizeCircle(t *testing.T) {
	for _, parents := range [][2]string{{"a", ""}, {"b", "a"}} {
		got := Summarize("job", []Span{
			{ID: "a", Parent: parents[0], End: 5},
			{ID: "b", Parent: parents[1], End: 5},
			{ID: "p", Parent: "a", Name: "exec", End: 5, Metered: true, CPU: 5},
		})

		if !slices.ContainsFunc(got.Top, func(n Name) bool { return n.Name == execPrefix }) {
			t.Errorf("Summarize = %+v, want the process with no call", got.Top)
		}
	}
}
