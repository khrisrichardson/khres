// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"slices"
	"testing"
)

// testCommitsCheck is a check that reads the Git history.
const testCommitsCheck = "grammar/commits"

// testHistory holds true for the checks that read the Git history.
var testHistory = map[string]bool{"conform/commits": true, testCommitsCheck: true}

// commitJobs returns the jobs withCommits makes of plan with testHistory.
func commitJobs(t *testing.T, plan string) []testJob {
	t.Helper()

	got, err := withCommits(plan, testHistory)
	if err != nil {
		t.Fatal(err)
	}

	var jobs []testJob
	if err := json.Unmarshal([]byte(got), &jobs); err != nil {
		t.Fatal(err)
	}

	return jobs
}

// The checks that read the Git history run in one job, which skips what
// every module of theirs skips, and restores and keeps caches of its own; a module left with nothing
// has no job, and one with other checks keeps them.
func TestCommits(t *testing.T) {
	jobs := commitJobs(t, `[
		{"job":"conform","checks":["conform/commits"],"collections":[],"skip":["a","b"],"keep":["d","c"]},
		{"job":"grammar","checks":["grammar/commits","grammar/files"],"collections":[],
			"skip":["b","c"],"keep":["d"]},
		{"job":"lint","checks":["lint/files"],"collections":[],"skip":["a"]}]`)

	if len(jobs) != 3 {
		t.Fatalf("got %d jobs, want 3: %+v", len(jobs), jobs)
	}

	if j := jobs[0]; j.Job != "grammar" || !slices.Equal(j.Checks, []string{"grammar/files"}) {
		t.Errorf("the grammar job = %+v, want it to keep its files check", j)
	}

	if j := jobs[1]; j.Job != "lint" || !slices.Equal(j.Checks, []string{"lint/files"}) {
		t.Errorf("the lint job = %+v, want it as it was", j)
	}

	moved := []string{"conform/commits", testCommitsCheck}

	j := jobs[2]
	if j.Job != commitsJob || !slices.Equal(j.Checks, moved) ||
		!slices.Equal(j.Skip, []string{"b"}) || !slices.Equal(j.Keep, []string{"c", "d"}) ||
		j.Saver != commitsJob || !slices.Equal(j.Restore, []string{commitsJob}) {
		t.Errorf("the commits job = %+v", j)
	}
}

// A plan with no check that reads the Git history is as it was, with no
// commits job.
func TestCommitsNone(t *testing.T) {
	plan := `[{"job":"lint","checks":["lint/files"],"collections":[],"skip":[]}]`

	jobs := commitJobs(t, plan)
	if len(jobs) != 1 || jobs[0].Job != "lint" {
		t.Errorf("jobs = %+v, want the lint job alone", jobs)
	}

	if jobs := commitJobs(t, `[]`); len(jobs) != 0 {
		t.Errorf("jobs of an empty plan = %+v", jobs)
	}

	if _, err := withCommits(`{`, testHistory); err == nil {
		t.Error("a plan that is not JSON: want an error")
	}
}

// A module whose collection still runs keeps its job when its only check
// moves to the commits job.
func TestCommitsKeepCollections(t *testing.T) {
	jobs := commitJobs(t, `[{"job":"conform","checks":["conform/commits"],`+
		`"collections":[{"check":"conform/items","dimension":"d","keys":["k"]}],"skip":[]}]`)

	if len(jobs) != 2 || jobs[0].Job != "conform" || len(jobs[0].Checks) != 0 ||
		len(jobs[0].Collections) != 1 || jobs[1].Job != commitsJob {
		t.Errorf("jobs = %+v", jobs)
	}
}
