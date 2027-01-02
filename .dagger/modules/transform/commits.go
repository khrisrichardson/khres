// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"slices"
)

// commitsJob names the one job that runs every check that reads the Git
// history.
const commitsJob = "commits"

// withCommits returns plan, as withShards gives it, with every check that reads
// the Git history, which history holds true for, in one job named commits: such
// a check reads a pull request's commits, not its files, so every change affects
// it, and a job of each one's own would start a runner and an engine, about two
// minutes, to read a few commit messages. The checks stay checks of their own,
// each with its own result. The job restores and keeps cache volumes of its own, as
// the shared job does: those of every module whose checks it runs, but those all of
// them skip. A module left with nothing to run has no job.
func withCommits(plan string, history map[string]bool) (string, error) {
	var jobs []map[string]any
	if err := json.Unmarshal([]byte(plan), &jobs); err != nil {
		return "", fmt.Errorf("read the plan: %w", err)
	}

	var (
		out         []map[string]any
		moved, keep []string
		skips       [][]string
	)

	for _, job := range jobs {
		var checks, skip, keeps []string
		if err := remarshal(job["checks"], &checks); err != nil {
			return "", fmt.Errorf("read the checks of %v: %w", job["job"], err)
		}

		if err := remarshal(job["skip"], &skip); err != nil {
			return "", fmt.Errorf("read the skip of %v: %w", job["job"], err)
		}

		if err := remarshal(job["keep"], &keeps); err != nil {
			return "", fmt.Errorf("read the keep of %v: %w", job["job"], err)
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
		keep = append(keep, keeps...)

		if collections, _ := job["collections"].([]any); len(kept) > 0 || len(collections) > 0 {
			job["checks"] = kept
			out = append(out, job)
		}
	}

	if len(moved) > 0 {
		slices.Sort(moved)
		slices.Sort(keep)
		out = append(out, map[string]any{
			"job": commitsJob, "checks": moved, "collections": []any{},
			"skip": common(skips), "keep": slices.Compact(keep),
			"saver": commitsJob, "restore": []string{commitsJob}, "grown": grownMegabytes,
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
