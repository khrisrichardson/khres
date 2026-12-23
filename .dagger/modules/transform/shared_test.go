// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The modules of the tests that share a job, and their checks.
const (
	testGit     = "git"
	testTalos   = "talos"
	testMarkers = "git/markers"
	testPorts   = "talos/ports"
	testFiles   = "talos/files"
)

// testMembers are the modules of the tests that share a job.
var testMembers = []string{testGit, testTalos}

// testNetwork holds every check of the tests, true for one that reads the
// network.
func testNetwork() map[string]bool {
	return map[string]bool{
		testMarkers: false, testPorts: false, testFiles: false,
		"lint/files": false, testCommitsCheck: false,
	}
}

// sharedJobs returns the jobs withShared makes of plan with testMembers and
// network.
func sharedJobs(t *testing.T, plan string, network map[string]bool) []planJob {
	t.Helper()

	got, err := withShared(plan, testMembers, network)
	if err != nil {
		t.Fatal(err)
	}

	var jobs []planJob
	if err := json.Unmarshal([]byte(got), &jobs); err != nil {
		t.Fatal(err)
	}

	return jobs
}

// sharedPlan is a plan of two modules that share a job, one that does not, and
// the commits job, which is no module's.
const sharedPlan = `[
	{"daggerModule":"talos","job":"talos","checks":["talos/ports"],
	 "collections":[{"check":"talos/files","dimension":"d","keys":["k"]}],
	 "skip":["a","b"],"keep":["t","go"],"saver":"talos","restore":["talos"],"grown":256},
	{"daggerModule":"lint","job":"lint","checks":["lint/files"],"collections":[],
	 "skip":["a"],"keep":["l"],"saver":"lint","restore":["lint"],"grown":256},
	{"daggerModule":"git","job":"git","checks":["git/markers"],"collections":[],
	 "skip":["b","c"],"keep":["go","g"],"saver":"git","restore":["git"],"grown":256},
	{"job":"commits","checks":["grammar/commits"],"collections":[],"skip":[],"keep":[]}]`

// The members' checks and collections run in one job, which skips only what
// each skips, keeps what any keeps, in caches of its own, and the other jobs
// stay as they were.
func TestShared(t *testing.T) {
	jobs := sharedJobs(t, sharedPlan, testNetwork())
	if len(jobs) != 3 || jobs[0].Job != testModule || jobs[1].Job != commitsJob {
		t.Fatalf("jobs = %+v, want lint, commits and shared", jobs)
	}

	if j := jobs[0]; j.Saver != testModule || !slices.Equal(j.Skip, []string{"a"}) {
		t.Errorf("the lint job = %+v, want it as it was", j)
	}

	want := planJob{
		Job: sharedJob, Checks: []string{testMarkers, testPorts},
		Collections: []planCollection{{Check: testFiles, Dimension: "d", Keys: []string{"k"}}},
		Skip:        []string{"b"}, Keep: []string{"g", "go", "t"},
		Saver: sharedJob, Restore: []string{sharedJob}, Grown: grownMegabytes,
	}
	if j := jobs[2]; !reflect.DeepEqual(j, want) {
		t.Errorf("the shared job = %+v, want %+v", j, want)
	}
}

// A member the plan runs a check of that reads the network keeps its own job,
// whether the check runs whole or for some items.
func TestSharedNetwork(t *testing.T) {
	for _, check := range []string{testPorts, testFiles} {
		network := testNetwork()
		network[check] = true

		jobs := sharedJobs(t, sharedPlan, network)
		if len(jobs) != 4 || jobs[0].Job != testTalos || jobs[0].Saver != testTalos {
			t.Fatalf("%s reads the network: jobs = %+v, want talos's own", check, jobs)
		}

		if j := jobs[3]; j.Job != sharedJob || !slices.Equal(j.Checks, []string{testMarkers}) {
			t.Errorf("%s reads the network: the shared job = %+v, want git's check alone", check, j)
		}
	}
}

// A plan that reaches no member has no shared job.
func TestSharedNone(t *testing.T) {
	plan := `[{"daggerModule":"lint","job":"lint","checks":["lint/files"],"collections":[]}]`
	if jobs := sharedJobs(t, plan, testNetwork()); len(jobs) != 1 || jobs[0].Job != testModule {
		t.Errorf("jobs = %+v, want the lint job alone", jobs)
	}

	got, err := withShared(`[]`, testMembers, testNetwork())
	if err != nil || got != `[]` {
		t.Errorf("an empty plan = %s, %v, want []", got, err)
	}
}

// Every name the plan runs that Dagger does not find is an error that says so,
// in any job, whole or for some items, and so is a member with no check.
func TestSharedUnknown(t *testing.T) {
	for _, c := range []struct {
		name, plan string
		members    []string
		want       []string
	}{
		{
			"a check of a shared and of another job",
			strings.NewReplacer(testMarkers, "git/marker", "lint/files", "lint/file").Replace(sharedPlan),
			testMembers,
			[]string{"the job git runs git/marker,", "the job lint runs lint/file,"},
		},
		{
			"a collection's check",
			strings.Replace(sharedPlan, testFiles, "talos/file", 1),
			testMembers,
			[]string{"the job talos runs talos/file,"},
		},
		{"a member", sharedPlan, []string{testGit, "gone"}, []string{"sharedModules names gone,"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := withShared(c.plan, c.members, testNetwork())
			if err == nil {
				t.Fatal("want an error")
			}

			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v, want it to hold %q", err, want)
				}
			}
		})
	}
}

// A plan that does not parse is an error.
func TestSharedMalformed(t *testing.T) {
	for _, plan := range []string{`{`, `[{"checks":[]}]`, `[{"job":"git","checks":[1]}]`} {
		if _, err := withShared(plan, testMembers, testNetwork()); err == nil {
			t.Errorf("the plan %s: want an error", plan)
		}
	}
}

// A check CI spreads over several jobs is of no module that shares one.
func TestSharedNotSpread(t *testing.T) {
	for check := range shardCounts {
		if module, _, _ := strings.Cut(check, "/"); slices.Contains(sharedModules, module) {
			t.Errorf("%s both shares a job and spreads %s over several", module, check)
		}
	}
}
