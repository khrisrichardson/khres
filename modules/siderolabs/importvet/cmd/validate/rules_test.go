// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// A rule file whose keys importvet has is accepted, whatever their values,
// which importvet judges itself, as is an empty one.
func TestKnown(t *testing.T) {
	for _, contents := range []string{
		"rules:\n- action: deny\n  regexp: ^dagger/\n  stop: true\n- action: allow\n  set: std\n",
		"rules:\n- action: perhaps\n",
		"# nothing yet\n",
		"",
	} {
		if err := known("a/.importvet.yaml", contents); err != nil {
			t.Errorf("known(%q) = %v", contents, err)
		}
	}
}

// A key importvet does not have is an error with the file, the line and the
// key, at the top or in a rule, and so is a file that does not parse.
func TestKnownRefuses(t *testing.T) {
	for contents, want := range map[string]string{
		"rules:\n- action: deny\n  regex: ^dagger/\n": "line 3: field regex not found",
		"rule:\n- action: deny\n":                     "line 1: field rule not found",
		"rules: [":                                    "yaml: line 1",
	} {
		err := known("a/.importvet.yaml", contents)
		if err == nil || !strings.Contains(err.Error(), "a/.importvet.yaml: ") ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("known(%q) = %v, want the file and %q", contents, err, want)
		}
	}
}
