// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsrenovate "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"

	"dagger/pins/internal/dagger/clients/renovate"
	"dagger/pins/lookups"
	"dagger/pins/updates"
)

// askRenovate returns what Renovate finds of the marked pins of source at now.
func (p *Pins) askRenovate(
	ctx context.Context, source tree.Tree, now time.Time,
) (*lookups.LookedUp, error) {
	pins, err := renovatePins(ctx, source, gitTags)
	if err != nil {
		return nil, err
	}

	return p.askAbout(ctx, source, pins, now)
}

// askAbout returns what Renovate finds of pins, each held to what the update policy of
// source says of it at now.
func (p *Pins) askAbout(
	ctx context.Context, source tree.Tree, pins []pinsrenovate.Pin, now time.Time,
) (*lookups.LookedUp, error) {
	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	asked, err := pinsrenovate.Ask(pins, rules.On(now), p.ReleaseAgeDays)
	if err != nil {
		return nil, err
	}

	found, problems := asked.Found(answersTo(asked.Runs,
		func(run *pinsrenovate.Run) pinsrenovate.Answer { return p.answerOf(ctx, run) }))

	cutoffOf, err := updates.Cutoffs(ctx, source, now, p.ReleaseAgeDays)
	if err != nil {
		return nil, err
	}

	updates.TakeDates(ctx, found, cutoffOf, updates.Dates{Branch: oldEnough, Archive: archiveDate})

	if unknown := updates.TakeFixes(ctx, found, knownVulnerabilities); unknown != nil {
		problems = append(problems, "which releases fix a known vulnerability is unknown, so "+
			"each waited for its age: "+unknown.Error())
	}

	return &lookups.LookedUp{Found: found, Problems: problems}, nil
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
func (p *Pins) answerOf(ctx context.Context, run *pinsrenovate.Run) pinsrenovate.Answer {
	source := core.NewDirectory().
		WithNewFile(pinsrenovate.ConfigFile, run.Config).
		WithNewFile(pinsrenovate.PackagesFile, run.Packages)

	tool := renovate.New(source)
	if p.GitHubToken != nil {
		tool = tool.WithGitHubToken(p.GitHubToken)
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
