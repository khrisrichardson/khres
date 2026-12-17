// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
	"time"
)

func TestReconciledSummary(t *testing.T) {
	log := "  found 2 generators, in this order: a/b, c/d, in 1.2s\n" +
		"  a/b ran in 3s; its ownership check took 0s\n" +
		"a/b: changed nothing, in 3s\n" +
		"    a/b writes x, which c/d reads or is built from\n" +
		"c/d: changed 2 files, in 1m4s\n"

	got := reconciledSummary(95*time.Second+400*time.Millisecond, log)
	for _, want := range []string{
		"**Reconcile:** every generated file is what its generator writes, found in 1m35s.\n",
		"| Generator | Did | Took |\n| :--- | :--- | ---: |\n" +
			"| `c/d` | changed 2 files | 1m4s |\n| `a/b` | changed nothing | 3s |\n",
		"<details><summary>Log</summary>\n\n```text\n" + log + "```\n\n</details>\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("summary lacks %q:\n%s", want, got)
		}
	}
}
