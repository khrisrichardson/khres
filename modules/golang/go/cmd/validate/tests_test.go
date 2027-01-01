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

// gathered returns the properties of the one package that stream, go test
// -json's output, reports on.
func gathered(t *testing.T, stream string) map[string]any {
	t.Helper()

	r, err := read(stream)
	if err != nil {
		t.Fatal(err)
	}

	run := outcome.NewRun("go test", "1.27.5")
	gather(run, r)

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

	for name, c := range map[string]struct {
		stream string
		ended  string
		tests  any
	}{
		"no test files": {events(actionSkip), actionSkip, nil},
		"no test ran":   {events(actionPass), actionPass, nil},
		"a test skipped itself": {
			events("run TestA", "skip TestA", actionPass),
			actionPass,
			map[string][]string{actionSkip: {exampleTest}},
		},
		"a test failed": {
			events("run TestA", "fail TestA", actionFail),
			actionFail,
			map[string][]string{actionFail: {exampleTest}},
		},
		"no event ends a test": {
			events("run TestB", "run TestA", "pass TestA", actionFail),
			actionFail,
			map[string][]string{actionPass: {exampleTest}, unfinished: {"TestB"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := gathered(t, c.stream)

			if got[endedProperty] != c.ended {
				t.Errorf("ended = %v, want %v", got[endedProperty], c.ended)
			}

			if !reflect.DeepEqual(got[testsProperty], c.tests) {
				t.Errorf("tests = %v, want %v", got[testsProperty], c.tests)
			}
		})
	}
}

// A run in which no test started is refused, though go test passes it, whether the build
// has no test file or has one that declares no test. One in which a test ran, or that
// found something, is not.
func TestUntested(t *testing.T) {
	const skipped = `{"Action":"output","Package":"m/a","Output":"?   \tm/a\t[no test files]\n"}` +
		"\n" + `{"Action":"skip","Package":"m/a"}` + "\n"

	for name, tc := range map[string]struct {
		stream string
		want   bool
	}{
		"no packages":   {"", true},
		"no test files": {skipped, true},
		"no test in the file": {
			skipped + `{"Action":"output","Package":"m/b","Output":"testing: warning: no tests to run\n"}` +
				"\n" + `{"Action":"pass","Package":"m/b"}`, true,
		},
		"one tested": {
			skipped + `{"Action":"run","Package":"m/b","Test":"TestB"}` + "\n" +
				`{"Action":"pass","Package":"m/b","Test":"TestB"}` + "\n" +
				`{"Action":"pass","Package":"m/b"}`, false,
		},
		"one skipped": {
			`{"Action":"run","Package":"m/b","Test":"TestB"}` + "\n" +
				`{"Action":"skip","Package":"m/b","Test":"TestB"}` + "\n" +
				`{"Action":"pass","Package":"m/b"}`, false,
		},
		"one failed": {skipped + `{"Action":"fail","Package":"m/b"}`, false},
	} {
		r, err := read(tc.stream)
		if err != nil {
			t.Fatal(err)
		}

		if err := untested(r); (err != nil) != tc.want {
			t.Errorf("%s: untested() = %v, want an error: %v", name, err, tc.want)
		}
	}
}
