// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"

	"dagger/transform/internal/dagger"
)

// sharedJob names the one job that runs the checks of every module of
// sharedModules, and the cache volumes it restores and keeps.
const sharedJob = "shared"

// ownModule is the name dagger.toml gives this module.
const ownModule = "transform"

// sharedModules are the modules whose checks CI runs in one job. Each checks
// for about a minute or less, and a job of its own spends as long again
// starting a runner and an engine, while GitHub runs 20 jobs at once, so the
// others wait. The list is kept by hand, since a job is timed whole, so a
// module that shares one has no time of its own to choose it by, and since a
// job whose modules changed from run to run would not find its caches. This is
// this repository's CI policy, as shardCounts is.
var sharedModules = []string{
	"actionlint-validate",
	"betterleaks-validate",
	"dagger-validate",
	"git-validate",
	"importvet-validate",
	"krm-functions-catalog-validate",
	"markdownlint-cli2-validate",
	"shellcheck-validate",
	"talos-validate",
	ownModule,
}

// Shared returns plan, as Commits gives it, with the jobs of the modules
// sharedModules names made one job, named shared, which runs every check of
// theirs, each still a check of its own with its own result. A module the plan
// runs a check of that reads the network, as its Files declare, keeps its job:
// the upgrade job finds that such a check failed by its job's name. The shared
// job restores and keeps cache volumes of its own: those of every module it
// runs, but those all of them skip.
//
// It is the plan's last step, so it also fails when a job names a check Dagger
// does not find: dagger check runs the rest and says nothing of that one.
func (*Transform) Shared(
	ctx context.Context,
	ws *dagger.Workspace,
	// The plan, as JSON, as Commits returns it.
	plan string,
) (string, error) {
	checks, err := directory.Checks(ctx, declaration.Sources(ws), ws.Artifacts())
	if err != nil {
		return "", err
	}

	network := map[string]bool{}

	for name, f := range checks {
		network[name] = f.Network
	}

	return withShared(plan, sharedModules, network)
}

// withShared returns plan with the jobs of members made one, as Shared does.
// network holds every check of the workspace, true for one that reads the
// network.
func withShared(plan string, members []string, network map[string]bool) (string, error) {
	var jobs []map[string]any
	if err := json.Unmarshal([]byte(plan), &jobs); err != nil {
		return "", fmt.Errorf("read the plan: %w", err)
	}

	if err := known(members, network); err != nil {
		return "", err
	}

	out := []any{}

	var (
		merged []*planJob
		errs   []error
	)

	for _, job := range jobs {
		var j planJob
		if err := remarshal(job, &j); err != nil {
			return "", fmt.Errorf("read the job %v of the plan: %w", job, err)
		}

		if j.Job == "" {
			return "", fmt.Errorf("a job of the plan has no name: %v", job)
		}

		reads := false

		for _, name := range j.names() {
			reads = reads || network[name]

			if _, ok := network[name]; !ok {
				errs = append(errs, fmt.Errorf(
					"the job %s runs %s, a check Dagger does not find", j.Job, name))
			}
		}

		if reads || !slices.Contains(members, j.Module) {
			out = append(out, job)

			continue
		}

		merged = append(merged, &j)
	}

	if err := errors.Join(errs...); err != nil {
		return "", err
	}

	b, err := json.Marshal(append(out, oneOf(merged)...))

	return string(b), err
}

// known fails naming each of members that has no check among checks, such as
// one the workspace has renamed or removed.
func known(members []string, checks map[string]bool) error {
	modules := map[string]bool{}

	for name := range checks {
		module, _, _ := strings.Cut(name, "/")
		modules[module] = true
	}

	var errs []error

	for _, m := range members {
		if !modules[m] {
			errs = append(errs, fmt.Errorf("sharedModules names %s, a module with no check", m))
		}
	}

	return errors.Join(errs...)
}

// planJob is a job of the plan, as the workflow's matrix reads it. The commits
// job, and the shared one, is no module's.
type planJob struct {
	Module      string           `json:"daggerModule,omitempty"`
	Job         string           `json:"job"`
	Checks      []string         `json:"checks"`
	Collections []planCollection `json:"collections"`
	Skip        []string         `json:"skip"`
	Keep        []string         `json:"keep"`
	Saver       string           `json:"saver"`
	Restore     []string         `json:"restore"`
	Grown       int              `json:"grown"`
}

// names returns the name of each check j runs, whole or some items of.
func (j *planJob) names() []string {
	out := slices.Clone(j.Checks)
	for _, c := range j.Collections {
		out = append(out, c.Check)
	}

	return out
}

// oneOf returns jobs made one, or nothing when there is none.
func oneOf(jobs []*planJob) []any {
	if len(jobs) == 0 {
		return nil
	}

	one := planJob{
		Job: sharedJob, Checks: []string{}, Collections: []planCollection{}, Keep: []string{},
		Saver: sharedJob, Restore: []string{sharedJob}, Grown: grownMegabytes,
	}
	skips := make([][]string, 0, len(jobs))

	for _, j := range jobs {
		one.Checks = append(one.Checks, j.Checks...)
		one.Collections = append(one.Collections, j.Collections...)
		one.Keep = append(one.Keep, j.Keep...)
		skips = append(skips, j.Skip)
	}

	slices.Sort(one.Checks)
	slices.Sort(one.Keep)
	one.Keep = slices.Compact(one.Keep)
	one.Skip = common(skips)

	return []any{one}
}
