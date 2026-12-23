// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// exampleTest is a test of examplePackage.
const exampleTest = "TestA"

// gathered returns the properties of the one package that streams, go test
// -json's output of a run each, report on.
func gathered(t *testing.T, streams ...string) map[string]any {
	t.Helper()

	reports := make([]report, 0, len(streams))

	for _, s := range streams {
		r, err := read(s)
		if err != nil {
			t.Fatal(err)
		}

		reports = append(reports, r)
	}

	run := outcome.NewRun("go test", "1.27.5")
	gather(run, reports)

	if len(run.Artifacts) != 1 {
		t.Fatalf("artifacts = %d, want one", len(run.Artifacts))
	}

	return run.Artifacts[0].Properties.Properties
}

// events returns a stream of the events of examplePackage, each an action and,
// after a space, the test it is about.
func events(lines ...string) string {
	var b strings.Builder

	for _, l := range lines {
		action, name, _ := strings.Cut(l, " ")
		b.WriteString(`{"Action":"` + action + `","Package":"` + examplePackage +
			`","Test":"` + name + "\"}\n")
	}

	return b.String()
}

// TestGatherSaysWhatRan holds each way a package can pass, or be skipped,
// without its tests having passed apart from the others.
func TestGatherSaysWhatRan(t *testing.T) {
	t.Parallel()

	skipped := events("run TestA", "skip TestA", actionPass)

	for name, c := range map[string]struct {
		streams []string
		ended   string
		tests   any
	}{
		"no test files": {[]string{events(actionSkip)}, actionSkip, nil},
		"no test ran":   {[]string{events(actionPass)}, actionPass, nil},
		"a test skipped itself": {
			[]string{skipped},
			actionPass,
			map[string][]string{actionSkip: {exampleTest}},
		},
		"the long run ran what the short one skipped": {
			[]string{skipped, events("run TestA", "pass TestA", actionPass)},
			actionPass,
			map[string][]string{actionPass: {exampleTest}},
		},
		"it failed in one run": {
			[]string{
				events("run TestA", "fail TestA", actionFail),
				events("run TestA", "pass TestA", actionPass),
			},
			actionFail,
			map[string][]string{actionFail: {exampleTest}},
		},
		"no event ends a test": {
			[]string{events("run TestB", "run TestA", "pass TestA", actionFail)},
			actionFail,
			map[string][]string{actionPass: {exampleTest}, unfinished: {"TestB"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := gathered(t, c.streams...)

			if got[endedProperty] != c.ended {
				t.Errorf("ended = %v, want %v", got[endedProperty], c.ended)
			}

			if !reflect.DeepEqual(got[testsProperty], c.tests) {
				t.Errorf("tests = %v, want %v", got[testsProperty], c.tests)
			}
		})
	}
}
