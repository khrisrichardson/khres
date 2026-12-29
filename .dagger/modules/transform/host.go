// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	cosignvalidate "dagger/transform/internal/dagger/clients/cosign-validate"
	"dagger/transform/internal/dagger/clients/kustomize"
	"dagger/transform/internal/dagger/clients/pins"
	"dagger/transform/moves"
	"dagger/transform/updates"
)

// host runs the pin transformers and the signature rules as Dagger's modules do,
// with the credentials t was given.
type host struct{ t *Transform }

// host returns what runs the pin transformers for t.
func (t *Transform) host() moves.Host[treedirectory.Tree] { return host{t} }

// pinsModule returns the pins module with the settings of t.
func (t *Transform) pinsModule() *pins.Pins {
	return pins.New(pins.PinsOpts{
		GitHubToken: t.GitHubToken, PrivateModules: t.PrivateModules,
		OneVersionGroups: t.OneVersionGroups, AnyVersionGroups: t.AnyVersionGroups,
	})
}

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

// Applied returns what the pins module does with source and report.
func (h host) Applied(
	ctx context.Context, source treedirectory.Tree, report string,
) (*pinsapply.Result, error) {
	applied := h.t.pinsModule().ApplyTo(source.Directory, core.NewFile("report.json", report))

	details, err := applied.Details().Contents(ctx)
	if err != nil {
		return nil, err
	}

	result := &pinsapply.Result{Written: map[string]string{}}
	if err = json.Unmarshal([]byte(details), result); err != nil {
		return nil, fmt.Errorf("read what apply did: %w", err)
	}

	changes := applied.Changes()

	files, err := changes.ModifiedPaths(ctx)
	if err != nil {
		return nil, err
	}

	after := changes.After()
	for _, file := range files {
		if result.Written[file], err = after.File(file).Contents(ctx); err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
	}

	return result, nil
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

// releasedBefore returns the release-age floor's cutoff for a run at now, as
// RFC 3339: the start of now's day, in UTC, less days, so every run of one day
// passes the pin transformers the same cutoff.
func releasedBefore(now time.Time, days int) (string, error) {
	at, err := policy.Cutoff(now, days)
	if err != nil {
		return "", err
	}

	return at.Format(time.RFC3339), nil
}

// attempt returns the credentials, the release-age floor and the update rules of a run
// over source at now.
func (t *Transform) attempt(
	ctx context.Context, source tree.Tree, now time.Time,
) (opts kustomize.KustomizeKrmFunctionAttemptOpts, err error) {
	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return opts, err
	}

	before, err := releasedBefore(now, rules.ReleaseAgeDays())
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
