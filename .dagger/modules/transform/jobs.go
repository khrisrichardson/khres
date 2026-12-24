// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"

	"dagger/transform/internal/dagger"
)

// Jobs returns the check jobs of plan, as reconcile plan gives it, for the
// workflow's matrix: one for each module, with the cache volumes it restores
// and keeps, but that a check of every Go module is spread over several, every
// check that reads only the commits is in one, and the short modules' checks
// are in one. Which jobs run the plan's checks is this repository's CI policy,
// so it lives here, not in the plan.
//
// It is one function, not one for each step, since each job names every cache
// it has no use for, so the jobs together outgrow what one argument of a
// command can hold, and the plan does not.
//
// It fails when a job names a check Dagger does not find: dagger check runs the
// rest and says nothing of that one.
func (*Transform) Jobs(
	ctx context.Context,
	ws *dagger.Workspace,
	// The plan, as JSON, as reconcile plan returns it.
	plan string,
) (string, error) {
	config, err := declaration.Files{Inputs: []string{declaration.Config}}.Source(ws).
		File(declaration.Config).Contents(ctx)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	checks, err := directory.Checks(ctx, declaration.Sources(ws), ws.Artifacts())
	if err != nil {
		return "", err
	}

	history, network := map[string]bool{}, map[string]bool{}
	for name, f := range checks {
		history[name], network[name] = f.History, f.Network
	}

	return jobs(plan, rules{
		config: config, history: history, network: network,
		counts: shardCounts, members: sharedModules,
		items: func(check string) (string, []string, error) { return items(ctx, ws, check) },
	})
}

// rules are what decides the jobs of a plan.
type rules struct {
	// config is the workspace's dagger.toml.
	config string
	// history and network hold every check of the workspace, true for one that
	// reads the Git history, and for one that reads the network.
	history, network map[string]bool
	// counts is how many shards each check that is spread has.
	counts map[string]int
	// members are the modules that share a job.
	members []string
	// items finds the items of a check.
	items itemsOf
}

// jobs returns the jobs of plan, as r decides them.
func jobs(plan string, r rules) (string, error) {
	out, err := withCaches(plan, r.config)
	if err != nil {
		return "", err
	}

	if out, err = withShards(out, r.counts, r.items); err != nil {
		return "", err
	}

	if out, err = withCommits(out, r.history); err != nil {
		return "", err
	}

	return withShared(out, r.members, r.network)
}
