// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// examplePackage is the package the events below are about.
const examplePackage = "example.com/m/p"

// TestRead checks that a stream's results are its leaf failing tests, its
// failed builds and the packages that failed with neither, and that its
// packages are those it reported an outcome for.
func TestRead(t *testing.T) {
	t.Parallel()

	const (
		q     = "example.com/m/q"
		qTest = q + " [" + q + ".test]"
	)

	stream := strings.Join([]string{
		`{"Action":"start","Package":"example.com/m/p"}`,
		`{"Action":"run","Package":"example.com/m/p","Test":"TestA"}`,
		`{"Action":"output","Package":"example.com/m/p","Test":"TestA/sub",` +
			`"Output":"    a_test.go:9: wrong\n"}`,
		`{"Action":"fail","Package":"example.com/m/p","Test":"TestA/sub"}`,
		`{"Action":"fail","Package":"example.com/m/p","Test":"TestA"}`,
		`{"Action":"pass","Package":"example.com/m/p","Test":"TestB"}`,
		`{"Action":"fail","Package":"example.com/m/p"}`,
		``,
		`{"ImportPath":"` + qTest + `","Action":"build-output","Output":"q.go:3:1: syntax error\n"}`,
		`{"ImportPath":"` + qTest + `","Action":"build-fail"}`,
		`{"Action":"fail","Package":"` + q + `","FailedBuild":"` + qTest + `"}`,
		`{"Action":"output","Package":"example.com/m/r","Output":"panic: init\n"}`,
		`{"Action":"fail","Package":"example.com/m/r"}`,
		`{"Action":"skip","Package":"example.com/m/s"}`,
		`{"Action":"pass","Package":"example.com/m/t"}`,
	}, "\n")

	r, err := read(stream)
	if err != nil {
		t.Fatal(err)
	}

	packages := strings.Join(r.Packages, " ")

	want := examplePackage + " " + q + " example.com/m/r example.com/m/s example.com/m/t"
	if packages != want {
		t.Errorf("packages = %q, want %q", packages, want)
	}

	got := make([]string, 0, len(r.Results))

	for _, result := range r.Results {
		got = append(got, *result.RuleID+" "+*result.Message.Text)
	}

	wanted := []string{
		ruleFailingTest + " TestA/sub:\n    a_test.go:9: wrong",
		ruleBuildFailure + " " + qTest + ":\nq.go:3:1: syntax error",
		rulePackageFailure + " example.com/m/r:\npanic: init",
	}

	if g, w := strings.Join(got, "\n--\n"), strings.Join(wanted, "\n--\n"); g != w {
		t.Errorf("results =\n%s\nwant\n%s", g, w)
	}
}

// TestReadRefusesText checks that a line that is not an event is an error,
// never a stream with nothing in it.
func TestReadRefusesText(t *testing.T) {
	t.Parallel()

	_, err := read("ok  \texample.com/m/p\t0.1s\n")
	if err == nil {
		t.Fatal("read accepted a line that is not an event")
	}
}
