// Package main is a Dagger module that brings every generated file of a
// Dagger workspace up to date, running each generator a change affects until
// none changes anything, and plans the checks a change affects.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile/workspace"

	"dagger/reconcile/internal/dagger"
)

// Reconcile runs a Dagger workspace's generators to a fixed point, and plans
// its checks, by what a change affects.
type Reconcile struct{}

// DaggerWorkspace reconciles the Dagger workspace: it returns the change that
// regenerates what a change leaves out of date, the checkout's uncommitted
// changes or everything changed since base.
//
// The changes affect each generator that reads what they change, or whose code
// they change, and what those write affects the next, until no generator changes
// anything. A generator that writes what another reads, or is built from, runs
// before it. With all, every generator runs, as after a change to everything.
// With network, so do those whose output changes with nothing here changing,
// such as the pins, whose sources publish new versions. With reverse, every
// tie of the order goes the other way.
//
// At the end, each generator whose last run changed something runs once more, and the
// reconcile fails with the name of one that changes its own output again: its stale check
// would fail on what the reconcile left. That holds of one that settles on its second run
// too. One that reads the network is left out, since its sources may have changed.
//
// It logs each generator it runs, what it
// did and how long it took.
func (*Reconcile) DaggerWorkspace(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history, such as a pull request's base, to
	// start from what changed since, not the uncommitted changes.
	// +optional
	base string,
	// Run every generator, not only those the changes affect.
	// +optional
	all bool,
	// Run the generators whose output changes with no change here, too.
	// +optional
	network bool,
	// Break every tie of the order the other way.
	// +optional
	reverse bool,
) (*dagger.Changeset, error) {
	return reconcileLogged(ctx, ws, base, reconcile.Options{
		All: all, Network: network, Reverse: reverse, Log: os.Stderr,
	})
}

// reconcileLogged runs the reconcile DaggerWorkspace describes, from the
// uncommitted changes or from what changed since base, with opts.
func reconcileLogged(
	ctx context.Context, ws *dagger.Workspace, base string, opts reconcile.Options,
) (*dagger.Changeset, error) {
	start := ws.Git().Uncommitted()
	if base != "" {
		start = workspace.Since(ws, base)
	} else if !opts.All && opts.Log != nil {
		// A clean checkout of a commit then affects nothing, whatever the commit
		// holds, so the log says what was left out.
		_, _ = fmt.Fprintln(opts.Log, "starting from the uncommitted changes alone; "+
			"pass --base=<commit> to reconcile what was committed since it")
	}

	return workspace.Reconcile(ctx, ws, start, opts)
}

// Reconciled fails when DaggerWorkspace, with the same arguments, would change
// anything: when a generated file is not what its generator writes from the
// workspace. The error holds the change, as a patch, and the reconcile's log.
// Otherwise it returns the log, in Markdown, for a pull request's summary: each
// generator it ran, what it did and how long it took. With neither base nor all, it
// judges the uncommitted changes, and fails when there are none to judge.
func (*Reconcile) Reconciled(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history, such as a pull request's base, to
	// start from what changed since, not the uncommitted changes.
	// +optional
	base string,
	// Run every generator, not only those the changes affect.
	// +optional
	all bool,
	// Break every tie of the order the other way.
	// +optional
	reverse bool,
) (string, error) {
	if base == "" && !all {
		clean, err := ws.Git().Uncommitted().IsEmpty(ctx)
		if err != nil {
			return "", err
		}

		if clean {
			return "", errNothingChanged
		}
	}

	var log strings.Builder

	began := time.Now()

	change, err := reconcileLogged(ctx, ws, base, reconcile.Options{
		All: all, Reverse: reverse, Log: io.MultiWriter(os.Stderr, &log),
	})
	if err != nil {
		return "", err
	}

	empty, err := change.IsEmpty(ctx)
	if err != nil {
		return "", err
	}

	if !empty {
		patch, err := change.AsPatch().Contents(ctx)
		if err != nil {
			return "", err
		}

		return "", errors.New("these generated files are not what their generators write; " +
			"run dagger call reconcile dagger-workspace -y:\n" + patch +
			"\nThe reconcile's log:\n" + log.String())
	}

	return reconciledSummary(time.Since(began), log.String()), nil
}

// errNothingChanged is why Reconciled judges nothing in a clean checkout.
var errNothingChanged = errors.New("nothing is uncommitted, so no generator would run and this " +
	"would examine nothing and pass: pass --base=<commit> to judge what was committed since it, " +
	"or --all to run every generator")

// reconciledSummary returns, in Markdown, a line saying the reconcile changed
// nothing, or that the change affects no generator, and how long it took, a table
// of the generators it ran, the slowest first, and then log, folded away.
func reconciledSummary(took time.Duration, log string) string {
	runs := generatorRuns(log)

	found := "every file of the generators below is what they write"
	if len(runs) == 0 {
		found = "the change affects no generator, so none ran"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "**Reconcile:** %s, found in %s.\n", found, took.Round(time.Second))

	if len(runs) > 0 {
		b.WriteString("\n| Generator | Did | Took |\n| :--- | :--- | ---: |\n")

		for _, r := range runs {
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n", r.name, r.did, r.took)
		}
	}

	fmt.Fprintf(&b, "\n<details><summary>Log</summary>\n\n```text\n%s```\n\n</details>\n", log)

	return b.String()
}

// generatorRun is a run of a generator, as the reconcile logs it.
type generatorRun struct {
	name, did string
	took      time.Duration
}

// runLine is the line the reconcile logs for each generator it runs: its name,
// what it did, and how long it took.
var runLine = regexp.MustCompile(`(?m)^(\S+): (.+), in (\S+)$`)

// generatorRuns returns the runs of generators log records, the slowest first.
func generatorRuns(log string) []generatorRun {
	var runs []generatorRun

	for _, m := range runLine.FindAllStringSubmatch(log, -1) {
		took, err := time.ParseDuration(m[3])
		if err != nil {
			continue
		}

		runs = append(runs, generatorRun{name: m[1], did: m[2], took: took})
	}

	slices.SortStableFunc(runs, func(a, b generatorRun) int { return cmp.Compare(b.took, a.took) })

	return runs
}

// Plan returns, as JSON, the checks that what changed since base affects, by
// module: an array of objects, each a module, the names of its checks, in the
// module's order, and its collections: for each check of a collection's items
// that the change affects only some items of, the check, the dimension that
// selects items, and their keys, to run as dagger check <check>
// --<dimension>=<key>.... A change affects a check as it affects a generator:
// through what the check declares it reads, or the files it is built from.
// With no base, it returns every check. With network, it returns instead the
// checks whose verdict follows the network, as their Files declare, for a run
// on a schedule to find what changed with no change here.
func (*Reconcile) Plan(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history, such as a pull request's base.
	// +optional
	base string,
	// Return the checks whose verdict follows the network, ignoring base.
	// +optional
	network bool,
) (string, error) {
	var (
		planned []workspace.Planned
		err     error
	)
	if network {
		planned, err = workspace.Network(ctx, ws)
	} else {
		var change *dagger.Changeset
		if base != "" {
			change = workspace.Since(ws, base)
		}

		planned, err = workspace.Checks(ctx, ws, change, base == "")
	}

	if err != nil {
		return "", err
	}

	type collection struct {
		Check     string   `json:"check"`
		Dimension string   `json:"dimension"`
		Keys      []string `json:"keys"`
	}

	type module struct {
		DaggerModule string       `json:"daggerModule"`
		Checks       []string     `json:"checks"`
		Collections  []collection `json:"collections"`
	}

	out := []module{}

	for _, p := range planned {
		m, _, _ := strings.Cut(p.Name, "/")
		if len(out) == 0 || out[len(out)-1].DaggerModule != m {
			out = append(out, module{DaggerModule: m, Checks: []string{}, Collections: []collection{}})
		}

		last := &out[len(out)-1]
		if p.Keys == nil {
			last.Checks = append(last.Checks, p.Name)

			continue
		}

		dim, derr := dimension(ctx, ws, p.Name)
		if derr != nil {
			return "", derr
		}

		last.Collections = append(last.Collections,
			collection{Check: p.Name, Dimension: dim, Keys: p.Keys})
	}

	b, err := json.Marshal(out)

	return string(b), err
}

// Affected returns, in Markdown, what a reconcile of what changed since base
// affects before it runs anything: the generators the change affects, the
// modules whose SDK code it generates again, and the directory the change
// affects the most of those through. What the affected generators write may
// affect more. It also lists the paths of the change that no check narrower than the
// whole tree reads, since a check that reads every file makes every path look
// guarded; it reports them and fails nothing, since whether one is acceptable
// is the workspace's choice.
func (*Reconcile) Affected(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history, such as a pull request's base.
	base string,
) (string, error) {
	change := workspace.Since(ws, base)

	r, err := workspace.AffectedBy(ctx, ws, change)
	if err != nil {
		return "", err
	}

	u, err := workspace.Unguarded(ctx, ws, change)
	if err != nil {
		return "", err
	}

	return r.String() + "\n" + u.String(), nil
}

// maxCommits bounds the commits History replays: a history with more fails
// rather than leaving some out of the tally.
const maxCommits = 1000

// History returns, in Markdown, what the commits of HEAD's history after since,
// up to until when given, affected, each commit's change against its first
// parent, as the workspace declares its generators and checks now: for each
// generator and check, how many of the commits affected it, and the paths that
// affected it most often. It answers what is affected too often, and through
// what, from the history alone. With
// durations, the seconds each check job took, as a JSON object such as
// .github/checks-durations.sh prints, it adds the minutes of CI each
// module's check jobs took over those commits, the jobs of its shards
// together.
func (*Reconcile) History(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history: the commits after it are replayed.
	since string,
	// The last commit to replay, a commit of HEAD's history; HEAD when empty.
	// +optional
	until string,
	// The seconds each check job took, by job name, as JSON.
	// +optional
	durations string,
) (string, error) {
	var seconds map[string]int
	if durations != "" {
		if err := json.Unmarshal([]byte(durations), &seconds); err != nil {
			return "", fmt.Errorf("read durations: %w", err)
		}
	}

	head := ws.Git().Head()

	repo := head.AsRepository()
	if until != "" {
		head = repo.Ref(until)
	}

	log, err := head.Log(ctx, core.GitRefLogOpts{Base: repo.Ref(since), Limit: maxCommits})
	if err != nil {
		return "", fmt.Errorf("read the history since %s: %w", since, err)
	}

	if len(log) >= maxCommits {
		return "", fmt.Errorf("more than %d commits since %s", maxCommits-1, since)
	}

	replayed, err := workspace.History(ctx, ws, log)
	if err != nil {
		return "", err
	}

	return workspace.Tally(replayed, byModule(seconds)), nil
}

// shardJob matches the name of a job that checks one shard of a module, as
// the transform module's shards names it, and holds the module's name.
var shardJob = regexp.MustCompile(`^(.+), shard \d+ of \d+$`)

// byModule returns the seconds of each check job, of jobs, by its module's
// name, the seconds of a module's shards added together.
func byModule(jobs map[string]int) map[string]int {
	modules := make(map[string]int, len(jobs))

	for job, seconds := range jobs {
		module := job
		if m := shardJob.FindStringSubmatch(job); m != nil {
			module = m[1]
		}

		modules[module] += seconds
	}

	return modules
}

// dimension returns the name of the dimension that selects the items of the
// collection whose check name is, as dagger check takes it as a flag.
func dimension(ctx context.Context, ws *dagger.Workspace, name string) (string, error) {
	defs, err := ws.Artifacts().FilterPath(strings.Split(name, "/")).DimensionDefinitions(ctx)
	if err != nil {
		return "", fmt.Errorf("find the items of %s: %w", name, err)
	}

	var collections []string

	for _, def := range defs {
		kind, err := def.Kind(ctx)
		if err != nil {
			return "", err
		}

		if kind != core.ArtifactDimensionKindCollection {
			continue
		}

		dim, err := def.Name(ctx)
		if err != nil {
			return "", err
		}

		collections = append(collections, dim)
	}

	if len(collections) != 1 {
		return "", fmt.Errorf("%s is a check of %d collections, not one", name, len(collections))
	}

	return collections[0], nil
}
