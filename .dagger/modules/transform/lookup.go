// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/transform/claims"
	"dagger/transform/internal/dagger"
	"dagger/transform/internal/dagger/clients/kustomize"
	"dagger/transform/marked"
	"dagger/transform/updates"
)

// lookupFiles is what Lookup reads: what Pins does.
var lookupFiles = declaration.Files{Inputs: declaration.AllFiles, Network: true}

// LookedUp is what Lookup found of the workspace's pins.
type LookedUp struct {
	// Outcome is how the run ended: clean, when every pin was looked up, whether or
	// not it is current; or could not run, when one was not.
	Outcome string
	// Reason names each pin that was not looked up, and why. It is empty when
	// Outcome is clean.
	Reason string
	// Receipt is the run in SARIF 2.1.0: the files whose pins it looked up.
	Receipt string
	// Report is Renovate's report.json, whatever the outcome.
	Report *dagger.File
}

// Lookup reports, for every marked pin of the workspace, whether it is current, and
// changes nothing.
//
// It looks the pins up as Pins does and holds the versions Pins holds, so it says
// what Pins would do. The report is Renovate's report.json, with each package
// named by its purl, as Apply reads it. A pin that is current has no update. One
// that moves has the version it moves to. One that is held has the version held
// back, with pendingChecks set and the reason in prBodyNotes. One written from a
// file of the workspace, as the engine's image is from dagger.toml, is skipped.
//
// A pin whose source could not be read has a warning that says why, and never
// reads as current. The others are still reported, and Outcome says that the run
// could not look up every pin. A version has a releaseTimestamp only where it is
// held for its age, since the lookups report no other's.
// +cache="session"
func (t *Transform) Lookup(ctx context.Context, ws *dagger.Workspace) (*LookedUp, error) {
	source := lookupFiles.Source(ws)

	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("transform lookup", version)

	found, problems, err := t.findings(ctx, source)
	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	lookedUp(run, found, problems)
	outcome.Record(ctx, run)

	return lookedUpOf(run, found, problems)
}

// findings returns what looking up the pins of source found of each, and what went
// wrong that is about no one pin.
func (t *Transform) findings(
	ctx context.Context, source *dagger.Directory,
) (found []pinsreport.Found, problems []string, err error) {
	before, err := marked.Read(ctx, treedirectory.Tree{Directory: source})
	if err != nil {
		return nil, nil, err
	}

	// Only the transformers and the signature rules read the stand-ins: what the report
	// and the update policy name is the pin where it stands.
	standIns, err := marked.StandInsOf(ctx, treedirectory.Tree{Directory: source}, before)
	if err != nil {
		return nil, nil, err
	}

	with := source
	for _, name := range slices.Sorted(maps.Keys(standIns.Files)) {
		with = with.WithNewFile(name, standIns.Files[name])
	}

	look, err := t.runTransformers(ctx, with, source)
	if err != nil {
		return nil, nil, err
	}

	for i := range look.results {
		r := &look.results[i]
		r.File, r.Detail = standIns.SourceOf(r.File), standIns.Said(r.Detail)
	}

	for _, failed := range look.failed {
		problems = append(problems, standIns.Said(declaration.Explain(failed).Error()))
	}

	// Which moves a signature rule rejects is asked of every move at once, so when
	// it cannot be told, none is known to be allowed.
	h, unchecked := holdPins(ctx, with, look.pinned)
	if unchecked != nil {
		h, unchecked = &holds{}, declaration.Explain(unchecked)
		problems = append(problems, unchecked.Error())
	}

	after, err := marked.Read(ctx, treedirectory.Tree{
		Directory: look.pinned.WithoutFiles(slices.Sorted(maps.Keys(standIns.Files))),
	})
	if err != nil {
		return nil, nil, err
	}

	err = standIns.Move(ctx, treedirectory.Tree{Directory: look.pinned}, after)
	if err != nil {
		return nil, nil, err
	}

	found, err = foundPins(before, after, look.results, h.held, unchecked)

	return found, problems, err
}

// lookedUp fills run with the files of found, or with why not every pin was looked
// up.
func lookedUp(run *sarif.Run, found []pinsreport.Found, problems []string) {
	files := make([]string, len(found))
	for i := range found {
		files[i] = found[i].Pin.File
	}

	slices.Sort(files)

	outcome.Reported(run, outcome.KindFile, slices.Compact(files)...)
	judge(run, nil)

	if wrong := slices.Concat(problems, pinsreport.Unread(found)); len(wrong) > 0 {
		outcome.Failed(run, errors.New(strings.Join(wrong, "\n")))
	}
}

// lookedUpOf returns how run ended, beside the report of found and problems.
func lookedUpOf(
	run *sarif.Run, found []pinsreport.Found, problems []string,
) (*LookedUp, error) {
	receipt, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("write the receipt: %w", err)
	}

	report, err := pinsreport.Write(found, problems)
	if err != nil {
		return nil, err
	}

	l := &LookedUp{
		Outcome: outcome.Of(run).String(), Receipt: string(receipt),
		Report: core.NewFile("report.json", report),
	}
	if err := outcome.Err(run); err != nil {
		l.Reason = err.Error()
	}

	return l, nil
}

// lookup is what the pin transformers did with a directory.
type lookup struct {
	// pinned is the directory with the pins moved, but those of a transformer that
	// failed.
	pinned *dagger.Directory
	// results are what each transformer reported of its pins.
	results []engineResult
	// failed is why each transformer that failed did.
	failed []error
}

// err returns why the lookup of any pin failed, with what each source said, or nil
// when none did.
func (l *lookup) err() error {
	return errors.Join(l.failed...)
}

// runTransformers runs every pin transformer over source, each on what the last wrote,
// held to the update policy of workspace, which source is or adds stand-ins to. One that
// fails changes nothing, and the rest still run.
func (t *Transform) runTransformers(
	ctx context.Context, source, workspace *dagger.Directory,
) (*lookup, error) {
	functions, err := kustomize.New().Functions(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("find the KRM functions: %w", err)
	}

	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	fns := make([]*kustomize.KustomizeKrmFunction, len(functions))
	for i := range functions {
		fns[i] = &functions[i]
	}

	transformers, err := claims.Set(ctx, fns, claims.Claimable(pins))
	if err != nil {
		return nil, err
	}

	opts, err := t.attempt(ctx, treedirectory.Tree{Directory: workspace}, time.Now())
	if err != nil {
		return nil, err
	}

	look := &lookup{pinned: source}

	for _, f := range transformers {
		name, err := f.Name(ctx)
		if err != nil {
			return nil, err
		}

		if err := look.run(ctx, name, f, opts); err != nil {
			look.failed = append(look.failed, err)
		}
	}

	return look, nil
}

// attempt returns the credentials, the release-age floor and the update rules of a run
// over source at now.
func (t *Transform) attempt(
	ctx context.Context, source tree.Tree, now time.Time,
) (opts kustomize.KustomizeKrmFunctionAttemptOpts, err error) {
	cutoff, err := releasedBefore(now, t.ReleaseAgeDays)
	if err != nil {
		return opts, err
	}

	stated, err := updates.Read(ctx, source, func(days int) (string, error) {
		return releasedBefore(now, days)
	})
	if err != nil {
		return opts, err
	}

	return kustomize.KustomizeKrmFunctionAttemptOpts{
		SSHPrivateKey:  t.SSHPrivateKey,
		DockerConfig:   t.DockerConfig,
		NpmToken:       t.NpmToken,
		GitHubToken:    t.GitHubToken,
		ReleasedBefore: cutoff,
		UpdateRules:    stated,
	}, nil
}

// run runs f, the transformer named name, on what those before it wrote, and keeps
// what it reported and, when it did not fail, what it wrote.
func (l *lookup) run(
	ctx context.Context, name string, f *kustomize.KustomizeKrmFunction,
	opts kustomize.KustomizeKrmFunctionAttemptOpts,
) error {
	attempt := f.Attempt(l.pinned, opts)

	failure, err := attempt.Failure(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	results, err := engineResults(ctx, attempt)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	if failure != "" {
		for i := range results {
			results[i].Failed = true
		}

		l.results = append(l.results, results...)

		return errors.New(failed(failure, results))
	}

	pinned, err := apply(ctx, l.pinned, attempt.Changes())
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	l.pinned, l.results = pinned, append(l.results, results...)

	return nil
}

// failed returns failure, which names the transformer that failed and why, with
// what each source its results could not read said, where failure only counts
// them.
func failed(failure string, results []engineResult) string {
	says := []string{failure}

	for i := range results {
		if r := &results[i]; r.Reason == reasonUnreadable && !strings.Contains(failure, r.Detail) {
			says = append(says, r.Detail)
		}
	}

	return strings.Join(says, "\n")
}

// engineResults returns what attempt's results say of the pins they are about,
// asking of them all at once. A result that is about no pin has no reason, and is
// left out.
func engineResults(
	ctx context.Context, attempt *kustomize.KustomizeAttempt,
) ([]engineResult, error) {
	reported, err := attempt.Results(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]engineResult, len(reported))
	errs := make([]error, len(reported))

	var wg sync.WaitGroup

	for i := range reported {
		wg.Go(func() { out[i], errs[i] = engineResultOf(ctx, &reported[i]) })
	}

	wg.Wait()

	return slices.DeleteFunc(out, func(r engineResult) bool { return r.Reason == "" }),
		errors.Join(errs...)
}

// engineResultOf reads one result, or only that it has no reason.
func engineResultOf(
	ctx context.Context, reported *kustomize.KustomizeResult,
) (r engineResult, err error) {
	if r.Reason, err = reported.Reason(ctx); err != nil || r.Reason == "" {
		return r, err
	}

	for _, field := range []struct {
		into *string
		read func(context.Context) (string, error)
	}{
		{&r.Source, reported.Source},
		{&r.Detail, reported.Detail},
		{&r.Setter, reported.Setter},
		{&r.File, reported.File},
		{&r.Version, reported.Version},
		{&r.Young, reported.Young},
		{&r.Published, reported.Published},
	} {
		if *field.into, err = field.read(ctx); err != nil {
			return r, err
		}
	}

	return r, nil
}
