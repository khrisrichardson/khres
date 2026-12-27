// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"dagger.io/dagger/core"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// failedList is what a run writes when one source of two could not be read.
const failedList = `apiVersion: config.kubernetes.io/v1
kind: ResourceList
items: []
results:
- message: '[` + pinA + `] current at 1.1.0'
  severity: info
  tags: {reason: current, source: ` + pinA + `, setter: a, version: 1.1.0, young: 1.2.0,
    published: "2026-12-10T00:00:00Z"}
- message: '[b] unreadable: no such host'
  severity: error
  tags: {reason: unreadable, source: b, setter: b, detail: no such host}
- message: 'b: no such host'
  severity: error
`

// A failed run's attempt has what it reported of each source and says why it
// failed in the sources' own words, and it gives no changes.
func TestFailedAttempt(t *testing.T) {
	a := failedAttempt(gitGit, &core.ExecError{ExitCode: 1, Stdout: failedList})

	if want := gitGit + ": b: no such host"; a.Failure != want {
		t.Errorf("Failure = %q, want %q", a.Failure, want)
	}

	if len(a.Results) != 3 {
		t.Fatalf("%d results, want 3", len(a.Results))
	}

	want := Result{
		Message: "[" + pinA + "] current at 1.1.0", Severity: string(framework.Info), URL: pinA,
		Reason: transform.ReasonCurrent, Source: pinA, Setter: "a", Version: pinnedVersion,
		Young: "1.2.0", Published: "2026-12-10T00:00:00Z",
	}
	if a.Results[0] != want {
		t.Errorf("Results[0] = %+v, want %+v", a.Results[0], want)
	}

	if r := a.Results[1]; r.Reason != transform.ReasonUnreadable || r.Detail != "no such host" {
		t.Errorf("Results[1] = %+v, want b unreadable", r)
	}

	if _, err := a.Changes(); err == nil || !strings.Contains(err.Error(), "no such host") {
		t.Errorf("Changes failed with %v, want the run's failure", err)
	}
}

// A run that wrote no whole results fails with its exit code and the end of what it
// said on standard error, without a credential, and has no results.
func TestFailedAttempt_NoResults(t *testing.T) {
	const url = "https://planted@example.invalid/a"

	_, half, _ := strings.Cut(failedList, "results:\n")

	for name, stdout := range map[string]string{
		"none": "", "cut": failedList[10:], "half a list": half,
	} {
		a := failedAttempt(gitGit, &core.ExecError{
			ExitCode: 3, Stdout: stdout, Stderr: strings.Repeat("x", 9000) + " " + url + ": killed\n",
		})

		if len(a.Results) != 0 {
			t.Errorf("%s: %d results, want none", name, len(a.Results))
		}

		if !strings.Contains(a.Failure, "exit code 3") || !strings.HasSuffix(a.Failure, "/a: killed") ||
			strings.Contains(a.Failure, "planted") || len(a.Failure) > 3000 {
			t.Errorf("%s: Failure = %q", name, a.Failure)
		}
	}
}

// A run that ended well but reported an error, as of a Transformer it could not
// load, failed too.
func TestResultSummary_Failure(t *testing.T) {
	for want, s := range map[string]*ResultSummary{
		"":               {Results: []Result{{Message: "a", Severity: string(framework.Info)}}},
		gitGit + ": bad": {Errors: 1, Results: []Result{{Message: "bad", Severity: severityError}}},
		gitGit + ": 1 errors": {
			Errors:  1,
			Results: []Result{{Severity: severityError, Reason: transform.ReasonUnreadable}},
		},
	} {
		if got := s.failure(gitGit); got != want {
			t.Errorf("failure = %q, want %q", got, want)
		}
	}
}
