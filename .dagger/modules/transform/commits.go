// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"

	"dagger/transform/internal/dagger"
)

// commitsJob names the one job that runs every check that reads the Git
// history.
const commitsJob = "commits"

// Commits returns plan, as Shards gives it, with every check that reads the
// Git history, as its Files declare, in one job named commits: such a check
// reads a pull request's commits, not its files, so every change reaches it,
// and a job of each one's own would start a runner and an engine, about two
// minutes, to read a few commit messages. The checks stay checks of their
// own, each with its own result. The job restores only the reconcile's cache
// volumes, but those every module whose checks it runs skips, and keeps none.
// A module left with nothing to run has no job.
func (*Transform) Commits(
	ctx context.Context,
	ws *dagger.Workspace,
	// The plan, as JSON, as Shards returns it.
	plan string,
) (string, error) {
	checks, err := directory.Checks(ctx, declaration.Sources(ws), ws.Artifacts())
	if err != nil {
		return "", err
	}

	history := map[string]bool{}

	for name, f := range checks {
		history[name] = f.History
	}

	return withCommits(plan, history)
}

// withCommits returns plan with every check history holds true for in one
// job, as Commits does.
func withCommits(plan string, history map[string]bool) (string, error) {
	var jobs []map[string]any
	if err := json.Unmarshal([]byte(plan), &jobs); err != nil {
		return "", fmt.Errorf("read the plan: %w", err)
	}

	var (
		out   []map[string]any
		moved []string
		skips [][]string
	)

	for _, job := range jobs {
		var checks, skip []string
		if err := remarshal(job["checks"], &checks); err != nil {
			return "", fmt.Errorf("read the checks of %v: %w", job["job"], err)
		}

		if err := remarshal(job["skip"], &skip); err != nil {
			return "", fmt.Errorf("read the skip of %v: %w", job["job"], err)
		}

		kept := slices.DeleteFunc(slices.Clone(checks), func(c string) bool { return history[c] })
		if len(kept) == len(checks) {
			out = append(out, job)

			continue
		}

		for _, c := range checks {
			if history[c] {
				moved = append(moved, c)
			}
		}

		skips = append(skips, skip)

		if collections, _ := job["collections"].([]any); len(kept) > 0 || len(collections) > 0 {
			job["checks"] = kept
			out = append(out, job)
		}
	}

	if len(moved) > 0 {
		slices.Sort(moved)
		out = append(out, map[string]any{
			"job": commitsJob, "checks": moved, "collections": []any{},
			"skip": common(skips), "keep": []string{}, "saver": "", "restore": []string{},
			"grown": grownMegabytes,
		})
	}

	if out == nil {
		out = []map[string]any{}
	}

	b, err := json.Marshal(out)

	return string(b), err
}

// common returns the entries every list of lists holds, sorted.
func common(lists [][]string) []string {
	out := []string{}
	if len(lists) == 0 {
		return out
	}

	for _, s := range lists[0] {
		every := true

		for _, l := range lists[1:] {
			if !slices.Contains(l, s) {
				every = false

				break
			}
		}

		if every && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}

	slices.Sort(out)

	return out
}
