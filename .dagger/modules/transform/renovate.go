// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsrenovate "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/transform/internal/dagger"
	"dagger/transform/internal/dagger/clients/renovate"
	"dagger/transform/moves"
	"dagger/transform/updates"
)

// LookupWithRenovate reports what Lookup does, as Renovate finds it, and changes nothing.
//
// Renovate asks each registry in a run of its own, all at once, and holds each pin to
// what update-policy.yaml says of it. A registry that refuses, as one over its limit
// does, costs its own pins, which have a warning that says so, and no others. A version
// that the policy or the release-age floor holds back is named, with pendingChecks set. So
// is a new commit of a Git branch, or an archive from a host outside GitHub, since neither
// has a date to tell its age by: it waits until a rule of the policy says that it may move
// without one, by minimumReleaseAgeBehaviour: timestamp-optional.
//
// A release that fixes a known vulnerability of the one a pin is at, or would move to,
// does not wait for its age, as osv.dev knows npm packages, crates, Wolfi packages and Go
// modules. The policy still keeps a pin from it.
//
// Apply still has to say of an image how old it is, since few image registries do, and of
// any version whether its signature rule accepts it. A Transformer's own policy is not
// read here: state it in update-policy.yaml.
// +cache="session"
func (t *Transform) LookupWithRenovate(
	ctx context.Context, ws *dagger.Workspace,
) (*LookedUp, error) {
	source := lookupFiles.Source(ws)

	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("transform lookup-with-renovate", version)

	workspace, now := treedirectory.Tree{Directory: source}, time.Now()

	found, err := t.askRenovate(ctx, workspace, now)
	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	lookedUp(run, found)
	outcome.Record(ctx, run)

	return lookedUpOf(ctx, run, found, workspace, now)
}

// CompareLookups returns, in Markdown, each marked pin of the workspace that Lookup and
// LookupWithRenovate would have Apply treat differently, with what each comes to and why,
// and changes nothing.
//
// Apply judges what either lookup offers, so the versions compared are the ones it would
// write. A pin that only one lookup knows a newer version of, or that one could not look
// up, is listed too, though both leave it where it is. The lookups run one after the
// other, so a release published in between is a difference that is neither's.
//
// The rules of update-policy.yaml whose day has passed follow, since they are there to
// remove.
// +cache="session"
func (t *Transform) CompareLookups(ctx context.Context, ws *dagger.Workspace) (string, error) {
	source := treedirectory.Tree{Directory: lookupFiles.Source(ws)}

	found, err := moves.Lookup(ctx, t.host(), source)
	if err != nil {
		return "", err
	}

	transformers, err := t.follow(ctx, "The transformers", source, found)
	if err != nil {
		return "", err
	}

	now := time.Now()
	if found, err = t.askRenovate(ctx, source, now); err != nil {
		return "", err
	}

	asked, err := t.follow(ctx, "Renovate", source, found)
	if err != nil {
		return "", err
	}

	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return "", err
	}

	return moves.Compare(transformers, asked, rules.Passed(now)), nil
}

// follow returns what applying found, which the lookup called name found of source, does.
func (t *Transform) follow(
	ctx context.Context, name string, source treedirectory.Tree, found *moves.LookedUp,
) (*moves.Followed, error) {
	report, err := pinsreport.Write(found.Found, found.Problems)
	if err != nil {
		return nil, err
	}

	applied, err := t.applyReport(ctx, source.Directory, report)
	if err != nil {
		return nil, fmt.Errorf("apply what %s found: %w", name, err)
	}

	moved := source.Directory
	for _, file := range slices.Sorted(maps.Keys(applied.Written)) {
		moved = moved.WithNewFile(file, applied.Written[file])
	}

	after, err := khrespins.Marked(ctx, treedirectory.Tree{Directory: moved})
	if err != nil {
		return nil, err
	}

	return &moves.Followed{Name: name, Found: found, Applied: applied, After: after}, nil
}

// askRenovate returns what Renovate finds of the marked pins of source at now.
func (t *Transform) askRenovate(
	ctx context.Context, source tree.Tree, now time.Time,
) (*moves.LookedUp, error) {
	pins, err := renovatePins(ctx, source, gitTags)
	if err != nil {
		return nil, err
	}

	return t.askAbout(ctx, source, pins, now)
}

// askAbout returns what Renovate finds of pins, each held to what the update policy of
// source says of it at now.
func (t *Transform) askAbout(
	ctx context.Context, source tree.Tree, pins []pinsrenovate.Pin, now time.Time,
) (*moves.LookedUp, error) {
	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	asked, err := pinsrenovate.Ask(pins, rules.On(now), t.ReleaseAgeDays)
	if err != nil {
		return nil, err
	}

	found, problems := asked.Found(answersTo(asked.Runs,
		func(run *pinsrenovate.Run) pinsrenovate.Answer { return t.answerOf(ctx, run) }))

	cutoffOf, err := updates.Cutoffs(ctx, source, now, t.ReleaseAgeDays,
		func(days int) (time.Time, error) { return cutoff(now, days) })
	if err != nil {
		return nil, err
	}

	updates.TakeDates(ctx, found, cutoffOf, updates.Dates{Branch: oldEnough, Archive: archiveDate})

	if unknown := updates.TakeFixes(ctx, found, knownVulnerabilities); unknown != nil {
		problems = append(problems, "which releases fix a known vulnerability is unknown, so "+
			"each waited for its age: "+unknown.Error())
	}

	return &moves.LookedUp{Found: found, Problems: problems}, nil
}

// answersTo returns what answer returns of each of runs, by its registry. It asks them all
// at once.
func answersTo(
	runs []pinsrenovate.Run, answer func(*pinsrenovate.Run) pinsrenovate.Answer,
) map[string]pinsrenovate.Answer {
	var (
		lock    sync.Mutex
		answers = map[string]pinsrenovate.Answer{}
		all     sync.WaitGroup
	)

	for i := range runs {
		all.Go(func() {
			said := answer(&runs[i])

			lock.Lock()
			defer lock.Unlock()

			answers[runs[i].Registry] = said
		})
	}

	all.Wait()

	return answers
}

// answerOf returns what Renovate says when it is asked run.
func (t *Transform) answerOf(ctx context.Context, run *pinsrenovate.Run) pinsrenovate.Answer {
	source := core.NewDirectory().
		WithNewFile(pinsrenovate.ConfigFile, run.Config).
		WithNewFile(pinsrenovate.PackagesFile, run.Packages)

	tool := renovate.New(source)
	if t.GitHubToken != nil {
		tool = tool.WithGitHubToken(t.GitHubToken)
	}

	looked := tool.Lookup()

	var (
		answer pinsrenovate.Answer
		err    error
	)

	if answer.Log, err = looked.Log().Contents(ctx); err != nil {
		answer.Err = declaration.Explain(err)

		return answer
	}

	if answer.ExitCode, err = looked.ExitCode(ctx); err != nil {
		answer.Err = declaration.Explain(err)

		return answer
	}

	if answer.Report, err = looked.Report().Contents(ctx); err != nil {
		answer.Err = declaration.Explain(err)
	}

	return answer
}

// renovatePins returns the marked pins of source as Renovate is asked about them: each
// with the file it is written from, and the tag, as tags reads a repository's, of one
// that is a commit alone.
func renovatePins(
	ctx context.Context, source tree.Tree,
	tags func(ctx context.Context, url string) (map[string]string, error),
) ([]pinsrenovate.Pin, error) {
	marked, err := khrespins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	pins := make([]pinsrenovate.Pin, len(marked))
	read, unread := map[string]map[string]string{}, map[string]error{}

	for i := range marked {
		pins[i].Pin = marked[i]

		contents, err := source.Contents(ctx, marked[i].File)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", marked[i].File, err)
		}

		if file, ok := khrespins.Followed(contents, marked[i].Line); ok {
			pins[i].Follows = file

			continue
		}

		address, ok := marked[i].CommitAlone()
		if !ok {
			continue
		}

		if _, ok := unread[address]; !ok {
			read[address], unread[address] = tags(ctx, address)
		}

		pins[i].Untold = unread[address]
		pins[i].Tag = pinsrenovate.TagOf(read[address], marked[i].Digest)
	}

	return pins, nil
}
