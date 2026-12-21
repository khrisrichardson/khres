// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The markers are built, not written, so this file holds none for the check
// to find.
var (
	ours   = strings.Repeat("<", 7)
	base   = strings.Repeat("|", 7)
	middle = strings.Repeat("=", 7)
	theirs = strings.Repeat(">", 7)
)

func TestConflicts(t *testing.T) {
	contents := "a: 1\n" +
		ours + " HEAD\n" +
		"b: 2\n" +
		base + " merged common ancestors\n" +
		"b: 1\n" +
		middle + "\n" +
		"b: 3\n" +
		theirs + " main\r\n" +
		ours + "\n"

	hits, read := conflicts("x.yaml", []byte(contents))
	if !read {
		t.Fatal("conflicts did not read a text file")
	}

	got := make([]string, 0, len(hits))
	for _, h := range hits {
		got = append(got, fmt.Sprintf("%s:%d: %s", h.file, h.line, h.text))
	}

	want := []string{
		"x.yaml:2: " + ours + " HEAD",
		"x.yaml:4: " + base + " merged common ancestors",
		"x.yaml:8: " + theirs + " main",
		"x.yaml:9: " + ours,
	}
	if !slices.Equal(got, want) {
		t.Errorf("conflicts =\n%q\nwant\n%q", got, want)
	}
}

func TestConflictsNone(t *testing.T) {
	for name, contents := range map[string]string{
		"a setext heading":   "Title\n" + middle + "\n",
		"a marker mid-line":  "x " + ours + " y\n",
		"a longer run":       ours + "< x\n",
		"a binary file":      ours + " HEAD\n\x00",
		"an empty file":      "",
		"a quoted diff line": "> " + theirs + " main\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got, _ := conflicts("f", []byte(contents)); len(got) != 0 {
				t.Errorf("conflicts = %v, want none", got)
			}
		})
	}
}

// A binary file is not read, so it is not one the check examined.
func TestConflictsBinaryUnread(t *testing.T) {
	if _, read := conflicts("f", []byte(ours+" HEAD\n\x00")); read {
		t.Error("conflicts read a binary file")
	}
}
