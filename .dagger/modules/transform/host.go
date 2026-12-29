// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"

	cosignvalidate "dagger/transform/internal/dagger/clients/cosign-validate"
	"dagger/transform/internal/dagger/clients/kustomize"
	"dagger/transform/moves"
	"dagger/transform/updates"
)

// host runs the pin transformers and the signature rules as Dagger's modules do,
// with the credentials t was given.
type host struct{ t *Transform }

// host returns what runs the pin transformers for t.
func (t *Transform) host() moves.Host[treedirectory.Tree] { return host{t} }

// Transformers returns the KRM functions the kustomize module finds in source, each
// held to the release-age floor and to the update rules of workspace.
func (h host) Transformers(
	ctx context.Context, source, workspace treedirectory.Tree,
) ([]moves.Transformer[treedirectory.Tree], error) {
	functions, err := kustomize.New().Functions(ctx, source.Directory)
	if err != nil {
		return nil, fmt.Errorf("find the KRM functions: %w", err)
	}

	opts, err := h.t.attempt(ctx, workspace, time.Now())
	if err != nil {
		return nil, err
	}

	out := make([]moves.Transformer[treedirectory.Tree], len(functions))
	for i := range functions {
		out[i] = &transformer{KustomizeKrmFunction: &functions[i], opts: opts}
	}

	return out, nil
}

// Rejected returns those of moved whose value in pinned cosign-validate says its
// signature rule rejects.
func (host) Rejected(
	ctx context.Context, pinned treedirectory.Tree, moved []string,
) ([]moves.Rejection, error) {
	rejected, err := cosignvalidate.New().Unverified(ctx, pinned.Directory, moved)
	if err != nil {
		return nil, err
	}

	out := make([]moves.Rejection, len(rejected))

	for i := range rejected {
		if out[i].Setter, err = rejected[i].Setter(ctx); err != nil {
			return nil, err
		}

		if out[i].Reason, err = rejected[i].Reason(ctx); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// Edited returns from with edits made to it.
func (host) Edited(
	ctx context.Context, from treedirectory.Tree, edits tree.Edits,
) (treedirectory.Tree, error) {
	changes, err := treedirectory.Edit(ctx, from.Directory, edits)
	if err != nil {
		return treedirectory.Tree{}, err
	}

	return treedirectory.Tree{Directory: changes.After()}, nil
}

// Applied returns what Apply does with source and report.
func (h host) Applied(
	ctx context.Context, source treedirectory.Tree, report string,
) (*pinsapply.Result, error) {
	return h.t.applyReport(ctx, source.Directory, report)
}

// transformer is a KRM function, run with opts.
type transformer struct {
	*kustomize.KustomizeKrmFunction

	opts kustomize.KustomizeKrmFunctionAttemptOpts
}

// Attempt runs the function over source, and evaluates what it changed, so a failure
// is reported by the transformer that caused it.
func (f *transformer) Attempt(
	ctx context.Context, source treedirectory.Tree,
) (*moves.Attempt[treedirectory.Tree], error) {
	attempt := f.KustomizeKrmFunction.Attempt(source.Directory, f.opts)

	failure, err := attempt.Failure(ctx)
	if err != nil {
		return nil, err
	}

	results, err := resultsOf(ctx, attempt)
	if err != nil {
		return nil, err
	}

	out := &moves.Attempt[treedirectory.Tree]{Failure: failure, Results: results}
	if failure != "" {
		return out, nil
	}

	changes := attempt.Changes()
	if _, err := changes.Sync(ctx); err != nil {
		return nil, err
	}

	out.Tree.Directory = source.Directory.WithChanges(changes)

	return out, nil
}

// day is how long a day is, which the release-age floor's cutoff is rounded to.
const day = 24 * time.Hour

// releasedBefore returns the release-age floor's cutoff for a run at now, as
// RFC 3339: the start of now's day, in UTC, less days, so every run of one day
// passes the pin transformers the same cutoff.
func releasedBefore(now time.Time, days int) (string, error) {
	at, err := cutoff(now, days)
	if err != nil {
		return "", err
	}

	return at.Format(time.RFC3339), nil
}

// cutoff returns the time releasedBefore writes.
func cutoff(now time.Time, days int) (time.Time, error) {
	if days < 0 {
		return time.Time{}, fmt.Errorf("releaseAgeDays is %d: a release's age is not negative", days)
	}

	return now.UTC().Truncate(day).Add(-time.Duration(days) * day), nil
}

// attempt returns the credentials, the release-age floor and the update rules of a run
// over source at now.
func (t *Transform) attempt(
	ctx context.Context, source tree.Tree, now time.Time,
) (opts kustomize.KustomizeKrmFunctionAttemptOpts, err error) {
	before, err := releasedBefore(now, t.ReleaseAgeDays)
	if err != nil {
		return opts, err
	}

	stated, err := updates.Read(ctx, source, now, func(days int) (string, error) {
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
		ReleasedBefore: before,
		UpdateRules:    stated,
	}, nil
}

// resultsOf returns what attempt's results say of the pins they are about,
// asking of them all at once. A result that is about no pin has no reason, and is
// left out.
func resultsOf(
	ctx context.Context, attempt *kustomize.KustomizeAttempt,
) ([]moves.Result, error) {
	reported, err := attempt.Results(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]moves.Result, len(reported))
	errs := make([]error, len(reported))

	var wg sync.WaitGroup

	for i := range reported {
		wg.Go(func() { out[i], errs[i] = resultOf(ctx, &reported[i]) })
	}

	wg.Wait()

	return slices.DeleteFunc(out, func(r moves.Result) bool { return r.Reason == "" }),
		errors.Join(errs...)
}

// resultOf reads one result, or only that it has no reason.
func resultOf(
	ctx context.Context, reported *kustomize.KustomizeResult,
) (r moves.Result, err error) {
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
