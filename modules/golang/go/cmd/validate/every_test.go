// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// TestTestsIn holds the functions go test starts apart from those it does not.
func TestTestsIn(t *testing.T) {
	t.Parallel()

	const source = `package x

import "testing"

func TestMain(m *testing.M)            {}
func TestA(t *testing.T)               {}
func Test(t *testing.T)                {}
func Test_b(t *testing.T)              {}
func Testify(t *testing.T)             {}
func TestTwo(t, u *testing.T)          {}
func TestGeneric[P any](t *testing.T)  {}
func FuzzA(f *testing.F)               {}
func BenchmarkA(b *testing.B)          {}
func helper(t *testing.T)              {}
func (suite) TestMethod(t *testing.T)  {}

func Example() {
	// Output: a
}

func ExampleEmpty() {
	// Output:
}

func ExampleCompiled() {}
`

	got, err := testsIn("x_test.go", source)
	if err != nil {
		t.Fatal(err)
	}

	slices.Sort(got)

	want := []string{"Example", "ExampleEmpty", "FuzzA", "Test", "TestA", "Test_b"}
	if !slices.Equal(got, want) {
		t.Errorf("tests = %v, want %v", got, want)
	}
}

// TestTestFiles joins each package's test files to its directory in the module.
func TestTestFiles(t *testing.T) {
	t.Parallel()

	got, err := testFiles(`{"ImportPath":"example.com/m","Module":{"Path":"example.com/m"},` +
		`"TestGoFiles":["a_test.go"]}
{"ImportPath":"example.com/m/p","Module":{"Path":"example.com/m"},"XTestGoFiles":["b_test.go"]}`)
	if err != nil {
		t.Fatal(err)
	}

	want := []testFile{
		{"example.com/m", "a_test.go"}, {"example.com/m/p", "p/b_test.go"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

// TestMissed finds each test that did not run, and none that did.
func TestMissed(t *testing.T) {
	t.Parallel()

	skipped := events("run TestA", "skip TestA", actionPass)
	ran := events("run TestA", "pass TestA", actionPass)

	for name, c := range map[string]struct {
		stream  string
		maySkip []string
		want    []string
	}{
		"it ran":     {ran, nil, nil},
		"it skipped": {skipped, nil, []string{ruleSkippedTest}},
		"it may skip": {
			skipped, []string{examplePackage + "." + exampleTest}, nil,
		},
		"it may skip and ran": {
			ran,
			[]string{examplePackage + "." + exampleTest},
			[]string{ruleVainException},
		},
		"a test of another package may skip": {
			skipped,
			[]string{examplePackage + "/other." + exampleTest},
			[]string{ruleSkippedTest},
		},
		"it never started":   {events(actionPass), nil, []string{ruleUnstartedTest}},
		"its package failed": {events(actionFail), nil, nil},
		"a subtest skipped": {
			events(
				"run TestA", "run TestA/b", "skip TestA/b", "pass TestA", actionPass),
			nil,
			[]string{ruleSkippedTest},
		},
		"a fuzz target skipped a seed": {
			events("run TestA", "pass TestA", "run FuzzA", "run FuzzA/seed#0",
				"skip FuzzA/seed#0", "pass FuzzA", actionPass),
			nil,
			nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r, err := read(c.stream)
			if err != nil {
				t.Fatal(err)
			}

			var got []string

			declared := []key{{examplePackage, exampleTest}}
			for _, m := range missed(declared, c.maySkip, r) {
				got = append(got, *m.RuleID)
			}

			if !slices.Equal(got, c.want) {
				t.Errorf("results = %v, want %v", got, c.want)
			}
		})
	}
}
