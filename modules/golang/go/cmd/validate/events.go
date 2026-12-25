// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// The rules of the results go test's events give: a test that failed, a
// package whose test binary did not build, and a package that failed with
// neither, as when its test binary panics outside a test or exits early; when
// every test must run, a test that was skipped, one that never started, and one
// that is let skip and does not; and an input a fuzz target fails on.
const (
	ruleFailingTest    = "failing-test"
	ruleBuildFailure   = "build-failure"
	rulePackageFailure = "package-failure"
	ruleSkippedTest    = "skipped-test"
	ruleUnstartedTest  = "unstarted-test"
	ruleVainException  = "vain-exception"
	ruleFailingInput   = "failing-input"
	actionRun          = "run"
	actionPass         = "pass"
	actionFail         = "fail"
	actionSkip         = "skip"
	actionOutput       = "output"
	actionBuildOutput  = "build-output"
)

// longestEvent is the longest line of go test's output read as one event, as
// when a test prints a long line without a newline.
const longestEvent = 16 << 20

// event is one line of go test -json's output, as cmd/test2json documents
// it, with the fields this reads.
type event struct {
	// Action is what happened: start, run, pause, cont, pass, bench, fail,
	// output or skip for a test or a package, and build-output or
	// build-fail for a test binary's build.
	Action string `json:"Action"`
	// Package is the package the event is about, and empty for a build's.
	Package string `json:"Package"`
	// Test is the test the event is about, and empty for a package's own.
	Test string `json:"Test"`
	// Output is the text of an output or build-output event.
	Output string `json:"Output"`
	// ImportPath names the build a build-output or build-fail event is
	// about.
	ImportPath string `json:"ImportPath"`
	// FailedBuild names, on a package's fail, the build that failed it.
	FailedBuild string `json:"FailedBuild"`
}

// report is what one go test run's events say: the packages it reported
// on, and what it found.
type report struct {
	// Packages are the packages go test reported an outcome for, in order.
	Packages []string
	// Ended is how each of Packages ended: pass, fail or skip, which is one
	// without test files. One whose tests were all skipped, or that ran none,
	// passes.
	Ended map[string]string
	// Tests is how each test that started ended: pass, fail, skip, or
	// unfinished when no event says.
	Tests map[key]string
	// Skips is what each test that was skipped printed, which says why.
	Skips map[key][]string
	// Results are the failing tests, the failed builds and the packages
	// that failed with neither.
	Results []*sarif.Result
}

// key names a test of a package.
type key struct{ pkg, test string }

// compare orders k and o by package, then by test.
func (k key) compare(o key) int {
	return cmp.Or(strings.Compare(k.pkg, o.pkg), strings.Compare(k.test, o.test))
}

// read returns the report of stream, go test -json's output: one result for
// each test that failed but for a parent of a failing subtest, whose failure
// is the subtest's, one for each package whose test binary did not build,
// and one for each package that failed with neither. A line that is not an
// event is an error, since a stream it cannot read is no report.
func read(stream string) (report, error) {
	var (
		r        = report{Ended: map[string]string{}, Tests: map[key]string{}, Skips: map[key][]string{}}
		outputs  = map[key][]string{}
		builds   = map[string][]string{}
		failed   []key
		failures = map[string]string{}
	)

	lines := bufio.NewScanner(strings.NewReader(stream))
	lines.Buffer(nil, longestEvent)

	for lines.Scan() {
		if strings.TrimSpace(lines.Text()) == "" {
			continue
		}

		var e event

		err := json.Unmarshal(lines.Bytes(), &e)
		if err != nil {
			return report{}, fmt.Errorf("read go test's events: %q: %w", lines.Text(), err)
		}

		k := key{e.Package, e.Test}
		r.note(&e)

		switch {
		case e.Action == actionOutput:
			outputs[k] = append(outputs[k], e.Output)
		case e.Action == actionBuildOutput:
			builds[e.ImportPath] = append(builds[e.ImportPath], e.Output)
		case e.Action == actionFail && e.Test != "":
			failed = append(failed, k)
		case e.Action == actionFail && e.Package != "":
			failures[e.Package] = e.FailedBuild
		}
	}

	err := lines.Err()
	if err != nil {
		return report{}, fmt.Errorf("read go test's events: %w", err)
	}

	for t, how := range r.Tests {
		if how == actionSkip {
			r.Skips[t] = outputs[t]
		}
	}

	r.Results = results(failed, failures, outputs, builds)

	return r, nil
}

// unfinished is how a test ended that started and that no event ends.
const unfinished = "unfinished"

// note records what e says of a package that ended, or of a test that started
// or ended.
func (r *report) note(e *event) {
	ends := ended(e.Action)

	switch {
	case e.Package == "" || !ends && e.Action != actionRun:
	case e.Test == "" && ends:
		if _, seen := r.Ended[e.Package]; !seen {
			r.Packages = append(r.Packages, e.Package)
			r.Ended[e.Package] = e.Action
		}
	case ends:
		r.Tests[key{e.Package, e.Test}] = e.Action
	case e.Test != "":
		r.Tests[key{e.Package, e.Test}] = unfinished
	}
}

// ended reports whether action ends a package or a test: pass, fail or skip.
func ended(action string) bool {
	return action == actionPass || action == actionFail || action == actionSkip
}

// ends are the ways a package or a test ends, worst first but for skip, which
// says nothing against another run in which it was not skipped.
var ends = []string{actionFail, unfinished, actionPass, actionSkip}

// combined returns how what ended a in one run and b in another ended in both,
// where "" is a run it was not in: skipped only when neither ran it.
func combined(a, b string) string {
	for _, e := range ends {
		if a == e || b == e {
			return e
		}
	}

	return ""
}

// results returns the results of a run's failing tests, failed, and its
// failing packages, failures, each mapped to the build that failed it, if
// one did, with each test's output and each build's.
func results(
	failed []key, failures map[string]string, outputs map[key][]string,
	builds map[string][]string,
) []*sarif.Result {
	var (
		found []*sarif.Result
		tests = map[string]bool{}
	)

	for _, k := range failed {
		if slices.ContainsFunc(failed, func(o key) bool {
			return o.pkg == k.pkg && strings.HasPrefix(o.test, k.test+"/")
		}) {
			continue
		}

		tests[k.pkg] = true
		found = append(found, result(ruleFailingTest, k.pkg, k.test, outputs[k]))
	}

	packages := make([]string, 0, len(failures))
	for p := range failures {
		packages = append(packages, p)
	}

	slices.Sort(packages)

	for _, p := range packages {
		switch build := failures[p]; {
		case build != "":
			found = append(found, result(ruleBuildFailure, p, build, builds[build]))
		case !tests[p]:
			found = append(found, result(rulePackageFailure, p, p, outputs[key{p, ""}]))
		}
	}

	return found
}

// result returns a result of rule in package pkg, about what, with output,
// the lines it printed, as its message.
func result(rule, pkg, what string, output []string) *sarif.Result {
	message := what
	if text := strings.TrimRight(strings.Join(output, ""), "\n"); text != "" {
		message += ":\n" + text
	}

	return sarif.NewRuleResult(rule).
		WithMessage(sarif.NewTextMessage(message)).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().WithArtifactLocation(
				sarif.NewSimpleArtifactLocation(pkg)))})
}
