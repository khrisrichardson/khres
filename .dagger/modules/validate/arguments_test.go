// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// shfmtRun is the DAG link of the function that runs shfmt.
const shfmtRun = "dag://#Shfmt.run"

// Arguments finds nothing when each case prints what it should, and otherwise
// each case that does not, at the function that ran it.
func TestArgumentsFindings(t *testing.T) {
	flag := passedArguments("-l")
	scan := "argument scan\n" + passedArguments()
	formatted := "if true; then\n\techo a\nfi\n"

	called, found := argumentsFindings(flag, scan, formatted, formatted)
	if len(found) != 0 {
		t.Errorf("argumentsFindings() of right output = %v, want none", found)
	}

	slices.Sort(called)

	if want := []string{
		shfmtRun, "dag://#Shfmt.withDirectory", "dag://#Shfmt.withFile",
		"dag://#Shfmt.withSecretFile", "dag://#Shfmt.withSecretVariable", "dag://#Shfmt.withStdin",
		"dag://#Syft.scan", "dag://#SyftCommand.stdout", "dag://#SyftCommand.withDirectory",
		"dag://#SyftCommand.withFile", "dag://#SyftCommand.withSecretFile",
		"dag://#SyftCommand.withSecretVariable",
	}; !slices.Equal(slices.Compact(called), want) {
		t.Errorf("argumentsFindings() called %v, want %v", called, want)
	}

	_, found = argumentsFindings(
		"argument -l\n", "argument scan\n", "if true;then\n", "")

	uris := make([]string, 0, len(found))
	for _, f := range found {
		uris = append(uris, f.URI)

		if f.Rule != ruleArguments {
			t.Errorf("rule = %s, want %s", f.Rule, ruleArguments)
		}
	}

	want := []string{
		shfmtRun, "dag://#Syft.scan", shfmtRun, "dag://#Shfmt.withStdin",
	}
	if !slices.Equal(uris, want) {
		t.Errorf("argumentsFindings() at %v, want %v", uris, want)
	}
}
