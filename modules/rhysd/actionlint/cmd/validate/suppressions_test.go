// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/koalaman/shellcheck/pkg/directive"
)

// Of actionlint's problems, those ShellCheck found are its comments, and one
// that names no rule is an error, not a comment fewer.
func TestCommentsAmong(t *testing.T) {
	const message = "shellcheck reported issue in this script: SC2086:info:1:6: " +
		"Double quote to prevent globbing and word splitting"

	got, err := commentsAmong([]problem{
		{Kind: "expression", Message: "SC1: not ShellCheck's", Path: "a.yaml", Line: 1},
		{Kind: shellcheckKind, Message: message, Path: "../probes/2.yaml", Line: 9},
	})
	if want := []directive.Comment{{File: "2.yaml", Line: 9, Code: 2086}}; err != nil ||
		!reflect.DeepEqual(got, want) {
		t.Errorf("commentsAmong = %+v, %v; want %+v", got, err, want)
	}

	for _, unread := range []string{"no rule", "SC99999999999999999999: too many digits"} {
		if got, err := commentsAmong([]problem{{Kind: shellcheckKind, Message: unread}}); err == nil {
			t.Errorf("commentsAmong(%q) = %+v; want an error", unread, got)
		}
	}
}

// A line is a directive when its own probe has a comment fewer, and it could not
// run when the control has none, or when a comment is of no line written as one.
func TestRead(t *testing.T) {
	written := []directive.Directive{{Line: 3}, {Line: 8}}
	names := []string{"control", "written", "probe", "0", "1"}

	for name, tc := range map[string]struct {
		// unknown is how many comments on an unknown key each of names has.
		unknown [5]int
		want    []directive.Directive
		fails   bool
	}{
		"both":                      {unknown: [5]int{1, 0, 2, 1, 1}, want: written},
		"one a comment of YAML":     {unknown: [5]int{1, 0, 1, 1, 0}, want: written[1:]},
		"neither":                   {unknown: [5]int{1, 0, 0, 0, 0}},
		"an unknown key as written": {unknown: [5]int{1, 1, 2, 2, 1}, want: written[1:]},
		"no control":                {unknown: [5]int{0, 0, 2, 1, 1}, fails: true},
		"one in a quoted script":    {unknown: [5]int{1, 0, 2, 2, 1}, fails: true},
	} {
		// Of another rule, which says nothing of directives.
		comments := []directive.Comment{{File: "control", Code: 2086}, {File: "probe", Code: 2086}}

		for i, n := range tc.unknown {
			for range n {
				comments = append(comments,
					directive.Comment{File: names[i], Code: directive.UnknownKeyCode})
			}
		}

		got, err := read(written, comments, names)
		if (err != nil) != tc.fails || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: read = %+v, %v; want %+v", name, got, err, tc.want)
		}
	}
}
