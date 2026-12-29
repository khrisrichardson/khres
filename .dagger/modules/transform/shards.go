// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"dagger/transform/internal/dagger"
)

// shardCounts holds, by name, each check of a collection's items that CI
// spreads over several jobs when a change affects more items than one shard
// holds, and how many shards it has. A change to golangci-lint's configuration
// or to the Dagger release affects every Go module, and one to a package of the
// engine most of them. One runner linted 91 of 110 modules in 25 minutes, when
// its job's 30 ran out. A shard is what one job runs in about ten, so a
// selection no larger than one stays one job. The shards are ranges of the
// items' sorted keys, of as
// near the same size as their count allows, so a shard holds neighbors, such
// as one project's modules, which share most of what they build, and an item
// added or gone moves only the items at the edges of ranges to another
// shard's cache volumes. A change to a count moves most items: it is an edit
// made knowingly. This is this repository's CI policy, beside which volumes each
// job restores and keeps, not the plan's.
var shardCounts = map[string]int{
	"golangci-lint-validate/modules/lint":   4,
	"go-validate/modules/test":              3,
	"vuln-validate/modules/vulnerabilities": 3,
}

// items returns the dimension that selects the items of the check named
// check, as dagger check takes it as a flag, and the keys of every item, as
// Dagger finds them.
func items(
	ctx context.Context, ws *dagger.Workspace, check string,
) (dimension string, keys []string, err error) {
	selected := ws.Artifacts().FilterPath(strings.Split(check, "/"))

	defs, err := selected.DimensionDefinitions(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("find the items of %s: %w", check, err)
	}

	var collections []string

	for _, def := range defs {
		kind, kindErr := def.Kind(ctx)
		if kindErr != nil {
			return "", nil, kindErr
		}

		if kind != core.ArtifactDimensionKindCollection {
			continue
		}

		name, nameErr := def.Name(ctx)
		if nameErr != nil {
			return "", nil, nameErr
		}

		collections = append(collections, name)
	}

	if len(collections) != 1 {
		return "", nil, fmt.Errorf("%s is a check of %d collections, not one", check, len(collections))
	}

	if keys, err = selected.DimensionKeys(ctx, collections[0]); err != nil {
		return "", nil, fmt.Errorf("list the items of %s: %w", check, err)
	}

	return collections[0], keys, nil
}

// grownMegabytes is how much a check job's own checks must grow a namespace of
// its module's cache volumes, beyond what it restored, for a job on main to
// keep it: Go's test results and race builds, or golangci-lint's analysis. A
// shard keeps that share of it, since it fills that share of the namespace.
const grownMegabytes = 256

// itemsOf gives the dimension that selects the items of the check named
// check, and the keys of every item.
type itemsOf func(check string) (dimension string, keys []string, err error)

// withShards returns plan, as withCaches gives it, with a job for each shard of
// a check counts spreads, when the plan selects more items of it than a shard
// holds: those items, by the shard their key falls in, each shard a job of its
// own, with the module's other checks in the first. Each job is named by job, and
// saver names the job whose own cache volumes it restores and keeps: its module,
// or of a shard, the shard, and restore lists those it restores. The job of a
// shard only some of whose items the plan selects restores the shard's caches and
// keeps none, since it holds only part of them. A selection no larger than a shard
// stays one job, which restores the caches of the shards its items fall in and
// keeps none.
func withShards(plan string, counts map[string]int, items itemsOf) (string, error) {
	var modules []map[string]any
	if err := json.Unmarshal([]byte(plan), &modules); err != nil {
		return "", fmt.Errorf("read the plan: %w", err)
	}

	out := []map[string]any{}

	for _, m := range modules {
		jobs, err := sharded(m, counts, items)
		if err != nil {
			return "", err
		}

		out = append(out, jobs...)
	}

	b, err := json.Marshal(out)

	return string(b), err
}

// planCollection is a check of a collection's items that the plan selects only
// some items of.
type planCollection struct {
	Check     string   `json:"check"`
	Dimension string   `json:"dimension"`
	Keys      []string `json:"keys"`
}

// planModule is a module of the plan: its name, and its checks and
// collections, which withShards reads, beside the fields it keeps as they are.
type planModule struct {
	fields      map[string]any
	name        string
	checks      []string
	collections []planCollection
}

// readModule reads the module m of the plan.
func readModule(m map[string]any) (planModule, error) {
	name, ok := m["daggerModule"].(string)
	if !ok {
		return planModule{}, fmt.Errorf("a module of the plan has no name: %v", m)
	}

	p := planModule{fields: m, name: name}

	if err := remarshal(m["checks"], &p.checks); err != nil {
		return planModule{}, fmt.Errorf("read the checks of %s: %w", name, err)
	}

	if err := remarshal(m["collections"], &p.collections); err != nil {
		return planModule{}, fmt.Errorf("read the collections of %s: %w", name, err)
	}

	return p, nil
}

// spreadOf returns the check of the module named module that counts spreads,
// or nothing, and fails when it spreads more than one.
func spreadOf(module string, counts map[string]int) (string, error) {
	spread := ""

	for check, n := range counts {
		if owner, _, _ := strings.Cut(check, "/"); owner != module {
			continue
		}

		if spread != "" || n < 1 {
			return "", fmt.Errorf("%s spreads %s and %s, but one check a module can", module, spread, check)
		}

		spread = check
	}

	return spread, nil
}

// sharded returns the jobs of the plan's module m, as withShards makes them.
func sharded(m map[string]any, counts map[string]int, items itemsOf) ([]map[string]any, error) {
	p, err := readModule(m)
	if err != nil {
		return nil, err
	}

	m["job"], m["saver"], m["restore"], m["grown"] = p.name, p.name, []string{p.name}, grownMegabytes

	spread, err := spreadOf(p.name, counts)
	if err != nil || spread == "" {
		return []map[string]any{m}, err
	}

	dimension, keys, err := items(spread)
	if err != nil {
		return nil, err
	}

	keys = slices.Sorted(slices.Values(keys))
	of := shardsOf(keys, counts[spread])

	for i, c := range p.collections {
		if c.Check != spread {
			continue
		}

		if len(c.Keys)*counts[spread] <= len(keys) {
			held := map[string]bool{}
			for _, key := range c.Keys {
				held[shardSaver(p.name, of[key])] = true
			}

			m["saver"], m["restore"] = "", slices.Sorted(maps.Keys(held))

			return []map[string]any{m}, nil
		}

		p.collections = slices.Delete(p.collections, i, i+1)

		return p.shardJobs(c, of, counts[spread]), nil
	}

	if !slices.Contains(p.checks, spread) {
		return []map[string]any{m}, nil
	}

	whole := planCollection{Check: spread, Dimension: dimension, Keys: keys}

	return p.shardJobs(whole, of, counts[spread]), nil
}

// shardJobs returns a job for each shard, of n, that holds an item of
// spread, a check of the module p with the items p selects of it, as of
// places every item; the first also runs the module's other checks and
// collections.
func (p planModule) shardJobs(spread planCollection, of map[string]int, n int) []map[string]any {
	sizes := make([]int, n)
	for _, shard := range of {
		sizes[shard]++
	}

	shards := make([][]string, n)
	for _, key := range spread.Keys {
		shards[of[key]] = append(shards[of[key]], key)
	}

	others := slices.DeleteFunc(slices.Clone(p.checks), func(c string) bool {
		return c == spread.Check
	})
	jobs := []map[string]any{}

	for i, shard := range shards {
		if len(shard) == 0 {
			continue
		}

		own := planCollection{Check: spread.Check, Dimension: spread.Dimension, Keys: shard}
		saver := shardSaver(p.name, i)

		job := maps.Clone(p.fields)
		job["job"] = fmt.Sprintf("%s, shard %d of %d", p.name, i+1, n)
		job["saver"], job["restore"], job["grown"] = saver, []string{saver}, grownMegabytes/n
		job["checks"], job["collections"] = []string{}, []planCollection{own}

		if len(shard) < sizes[i] {
			job["saver"] = ""
		}

		if len(jobs) == 0 {
			job["checks"], job["collections"] = others, append(slices.Clone(p.collections), own)
		}

		jobs = append(jobs, job)
	}

	if len(jobs) == 0 {
		p.fields["checks"] = others

		return []map[string]any{p.fields}
	}

	return jobs
}

// shardsOf returns, by key, the shard, of n, counted from 0, that each item
// of keys falls in: the keys, sorted, cut into n ranges whose sizes differ by
// one at most.
func shardsOf(keys []string, n int) map[string]int {
	sorted := slices.Sorted(slices.Values(keys))
	of := make(map[string]int, len(sorted))

	for i, key := range sorted {
		of[key] = i * n / len(sorted)
	}

	return of
}

// shardSaver returns the name the shard i, counted from 0, of the module
// named module keeps its own cache volumes under.
func shardSaver(module string, i int) string {
	return fmt.Sprintf("%s.shard-%d", module, i+1)
}

// remarshal decodes v, as json.Unmarshal decoded it into an any, into out.
func remarshal(v, out any) error {
	if v == nil {
		return nil
	}

	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %T: %w", v, err)
	}

	err = json.Unmarshal(b, out)
	if err != nil {
		return fmt.Errorf("read it back into %T: %w", out, err)
	}

	return nil
}
