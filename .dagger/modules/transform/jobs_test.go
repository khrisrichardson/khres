// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
)

// The jobs of a plan are those every step makes of it: the shards of the check
// that is spread, the commits job and the shared one, each with the volumes it
// skips.
func TestJobs(t *testing.T) {
	const (
		config = `
[modules.lint]
source = "modules/lint"

[modules.git]
source = "modules/git"

[modules.talos]
source = "modules/talos"

[modules.cargo]
source = "modules/cargo"
`
		plan = `[
			{"daggerModule":"lint","checks":["` + testSpread + `"],"collections":[]},
			{"daggerModule":"git","checks":["` + testCommitsCheck + `","` + testMarkers + `"],
				"collections":[]},
			{"daggerModule":"talos","checks":["` + testPorts + `"],"collections":[]}
		]`
	)

	network := testNetwork()
	network[testSpread] = false

	got, err := jobs(plan, rules{
		config: config, history: map[string]bool{testCommitsCheck: true}, network: network,
		counts: testCounts, members: testMembers, items: testItems,
	})
	if err != nil {
		t.Fatal(err)
	}

	var made []planJob
	if err := json.Unmarshal([]byte(got), &made); err != nil {
		t.Fatal(err)
	}

	checks, skips := map[string][]string{}, map[string][]string{}
	for _, j := range made {
		checks[j.Job], skips[j.Job] = j.names(), j.Skip
	}

	want := map[string][]string{
		"lint, shard 1 of 4": {testSpread}, "lint, shard 2 of 4": {testSpread},
		"lint, shard 3 of 4": {testSpread}, "lint, shard 4 of 4": {testSpread},
		commitsJob: {testCommitsCheck}, sharedJob: {testMarkers, testPorts},
	}
	if !maps.EqualFunc(checks, want, slices.Equal) {
		t.Errorf("jobs = %v, want %v", checks, want)
	}

	if want := []string{"mod(cargomodules/cargo)", "mod(lintmodules/lint)"}; !slices.Equal(
		skips[sharedJob], want) {
		t.Errorf("the shared job skips %q, want %q", skips[sharedJob], want)
	}

	if _, err := jobs(`[{"daggerModule":"absent"}]`, rules{config: config}); err == nil {
		t.Error("a module dagger.toml does not record is no error")
	}
}
