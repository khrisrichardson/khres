// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// The module, the check it spreads, another of its checks, and the dimension
// that selects the spread check's items, in the tests' plans.
const (
	testModule    = "lint"
	testSpread    = "lint/modules/check"
	testOther     = "lint/other"
	testDimension = "lint-module"
)

// testJob is a job of the plan as withShards returns it.
type testJob struct {
	Module      string           `json:"daggerModule"`
	Job         string           `json:"job"`
	Keep        []string         `json:"keep"`
	Saver       string           `json:"saver"`
	Restore     []string         `json:"restore"`
	Grown       int              `json:"grown"`
	Checks      []string         `json:"checks"`
	Collections []planCollection `json:"collections"`
	Skip        []string         `json:"skip"`
}

// testKeys are the items of the spread check, enough that each of its four
// shards holds several.
var testKeys = func() []string {
	keys := make([]string, 0, 40)
	for i := range 40 {
		keys = append(keys, fmt.Sprintf("modules/m%02d", i))
	}

	return keys
}()

// testCounts spreads testSpread over four shards.
var testCounts = map[string]int{testSpread: 4}

// testItems gives the dimension and testKeys of testSpread, and fails for any
// other check.
func testItems(check string) (dimension string, keys []string, err error) {
	if check != testSpread {
		return "", nil, errors.New("no collection")
	}

	return testDimension, testKeys, nil
}

// testPlan returns a plan of testModule that selects keys of testSpread, with
// the module's other checks and collections.
func testPlan(t *testing.T, keys, checks []string, others ...planCollection) string {
	t.Helper()

	own := planCollection{Check: testSpread, Dimension: testDimension, Keys: keys}

	plan, err := json.Marshal([]map[string]any{{
		"daggerModule": testModule, "checks": checks,
		"collections": slices.Concat([]planCollection{own}, others),
	}})
	if err != nil {
		t.Fatal(err)
	}

	return string(plan)
}

// shardJobs returns the jobs withShards makes of plan with testCounts.
func shardJobs(t *testing.T, plan string) []testJob {
	t.Helper()

	got, err := withShards(plan, testCounts, testItems)
	if err != nil {
		t.Fatal(err)
	}

	var jobs []testJob
	if err := json.Unmarshal([]byte(got), &jobs); err != nil {
		t.Fatal(err)
	}

	return jobs
}

// A plan that selects every item of a spread check runs a job for each shard,
// which together hold every item once, each job keeping its own caches, and
// the module's other checks run in the first.
func TestShardsWhole(t *testing.T) {
	jobs := shardJobs(t, `[{"daggerModule":"lint","checks":["lint/modules/check","lint/other"],`+
		`"collections":[],"skip":["s"]}]`)

	if len(jobs) != 4 {
		t.Fatalf("got %d jobs, want 4: %+v", len(jobs), jobs)
	}

	var all []string

	for i, j := range jobs {
		saver := fmt.Sprintf("lint.shard-%d", i+1)
		if j.Module != testModule || j.Job != fmt.Sprintf("lint, shard %d of 4", i+1) ||
			j.Saver != saver || !slices.Equal(j.Restore, []string{saver}) ||
			j.Grown != grownMegabytes/4 || !slices.Equal(j.Skip, []string{"s"}) {
			t.Errorf("job %d = %+v", i, j)
		}

		want := []string{}
		if i == 0 {
			want = []string{testOther}
		}

		if !slices.Equal(j.Checks, want) {
			t.Errorf("job %d runs %q, want %q", i, j.Checks, want)
		}

		c := j.Collections[len(j.Collections)-1]
		if c.Check != testSpread || c.Dimension != testDimension || len(c.Keys) == 0 {
			t.Fatalf("job %d runs %+v", i, j.Collections)
		}

		all = append(all, c.Keys...)
	}

	slices.Sort(all)

	if !slices.Equal(all, testKeys) {
		t.Errorf("the shards hold %q, want every item once", all)
	}
}

// Each item of a whole selection runs in the job of the shard it falls in.
func TestShardsWholePlaced(t *testing.T) {
	of := shardsOf(testKeys, 4)

	for i, j := range shardJobs(t, `[{"daggerModule":"lint","checks":["lint/modules/check"]}]`) {
		for _, key := range j.Collections[len(j.Collections)-1].Keys {
			if of[key] != i {
				t.Errorf("job %d runs %s, of shard %d", i, key, of[key]+1)
			}
		}
	}
}

// A plan that selects only some items of a spread check runs them in one job,
// which restores the caches of the shards they fall in and keeps none.
func TestShardsSome(t *testing.T) {
	keys := []string{testKeys[0], testKeys[len(testKeys)-1]}

	jobs := shardJobs(t, testPlan(t, keys, []string{}))
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1: %+v", len(jobs), jobs)
	}

	want := []string{"lint.shard-1", "lint.shard-4"}

	j := jobs[0]
	if j.Job != testModule || j.Saver != "" || !slices.Equal(j.Restore, want) ||
		!slices.Equal(j.Collections[0].Keys, keys) {
		t.Errorf("job = %+v, want it to restore %q and keep none", j, want)
	}
}

// A plan that selects more items of a spread check than a shard holds, but not
// every one, runs a job for each shard that has some, with the module's other
// checks and collections in the first. Only the job of a whole shard keeps the
// shard's caches.
func TestShardsMost(t *testing.T) {
	// The first shard whole, half of the second, none of the third, and one of
	// the fourth.
	keys := slices.Concat(testKeys[:15], testKeys[39:])
	other := planCollection{Check: "lint/files/check", Dimension: "lint-file", Keys: []string{"a"}}

	jobs := shardJobs(t, testPlan(t, keys, []string{testOther}, other))

	want := []struct {
		shard int
		saver string
		keys  []string
	}{
		{1, "lint.shard-1", testKeys[:10]},
		{2, "", testKeys[10:15]},
		{4, "", testKeys[39:]},
	}
	if len(jobs) != len(want) {
		t.Fatalf("got %d jobs, want %d: %+v", len(jobs), len(want), jobs)
	}

	for i, w := range want {
		j := jobs[i]

		restore := []string{fmt.Sprintf("lint.shard-%d", w.shard)}
		if j.Job != fmt.Sprintf("lint, shard %d of 4", w.shard) || j.Saver != w.saver ||
			!slices.Equal(j.Restore, restore) {
			t.Errorf("job %d = %+v, want shard %d, kept as %q", i, j, w.shard, w.saver)
		}

		if own := j.Collections[len(j.Collections)-1]; own.Check != testSpread ||
			!slices.Equal(own.Keys, w.keys) {
			t.Errorf("job %d runs %+v, want %q", i, own, w.keys)
		}
	}

	if !slices.Equal(jobs[0].Checks, []string{testOther}) || len(jobs[0].Collections) != 2 ||
		jobs[0].Collections[0].Check != other.Check || len(jobs[1].Collections) != 1 {
		t.Errorf("the others run in %+v, want in the first alone", jobs)
	}
}

// A selection as large as a shard is one job, and one item more is spread.
func TestShardsSize(t *testing.T) {
	for n, want := range map[int]int{10: 1, 11: 2} {
		if jobs := shardJobs(t, testPlan(t, testKeys[:n], []string{})); len(jobs) != want {
			t.Errorf("%d items ran in %d jobs, want %d", n, len(jobs), want)
		}
	}
}

// A module with no spread check is one job, named by the module, that
// restores and keeps its own caches.
func TestShardsNone(t *testing.T) {
	const module = "vet"

	jobs := shardJobs(t, `[{"daggerModule":"vet","checks":["vet/test"],"collections":[]}]`)

	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}

	j := jobs[0]
	if j.Job != module || j.Saver != module || !slices.Equal(j.Restore, []string{module}) ||
		j.Grown != grownMegabytes || !slices.Equal(j.Checks, []string{"vet/test"}) {
		t.Errorf("job = %+v", j)
	}
}

// The shards are as near the same size as the count allows, and an item
// added moves only items at the edges of the ranges to another shard.
func TestShardsOf(t *testing.T) {
	of := shardsOf(testKeys, 3)

	sizes := make([]int, 3)
	for _, i := range of {
		sizes[i]++
	}

	if slices.Max(sizes)-slices.Min(sizes) > 1 {
		t.Errorf("shard sizes %v differ by more than one", sizes)
	}

	added := shardsOf(append(slices.Clone(testKeys), "modules/m20a"), 3)

	moved := 0

	for _, key := range testKeys {
		if added[key] != of[key] {
			moved++
		}
	}

	if moved > 2 {
		t.Errorf("adding an item moved %d items, want at most two, at the edges", moved)
	}
}

// One module spreads one check at most, and a plan that is not JSON, a module
// with no name, or items that fail, fail.
func TestShardsRefused(t *testing.T) {
	two := map[string]int{testSpread: 4, "lint/modules/other": 2}
	if _, err := withShards(`[{"daggerModule":"lint","checks":[]}]`, two, testItems); err == nil {
		t.Error("a module spreading two checks: want an error")
	}

	if _, err := withShards(`{`, testCounts, testItems); err == nil {
		t.Error("a plan that is not JSON: want an error")
	}

	if _, err := withShards(`[{"checks":[]}]`, testCounts, testItems); err == nil {
		t.Error("a module with no name: want an error")
	}

	failing := func(string) (dimension string, keys []string, err error) {
		return "", nil, errors.New("no items")
	}

	whole := `[{"daggerModule":"lint","checks":["lint/modules/check"]}]`
	if _, err := withShards(whole, testCounts, failing); err == nil {
		t.Error("items failing: want an error")
	}
}
