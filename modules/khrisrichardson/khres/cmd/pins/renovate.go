// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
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
	ctx, err := p.withGitLogins(ctx)
	if err != nil {
		return nil, err
	}

	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	pins, err := renovatePins(ctx, source, rules.On(now), gitTags)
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

	logins, err := p.logins(ctx)
	if err != nil {
		return nil, err
	}

	tokens, err := p.npmTokens(ctx)
	if err != nil {
		return nil, err
	}

	tokens.askable(pins)

	if ctx, err = p.withGitLogins(ctx); err != nil {
		return nil, err
	}

	if ctx, err = p.withRoots(ctx); err != nil {
		return nil, err
	}

	wanting := gitLoginsOf(ctx).askable(ctx, pins)

	asked, err := pinsrenovate.Ask(pins, rules.On(now))
	if err != nil {
		return nil, err
	}

	answers := answersTo(asked.Runs, func(run *pinsrenovate.Run) pinsrenovate.Answer {
		npm := asked.NpmRegistries(run.Registry)

		return p.answerOf(ctx, run, logins, tokens, npm, wanting[run.Registry])
	})
	found, problems := asked.Found(answers)

	sayRefusals(ctx, fetch.RetryClient, pins, found)

	cutoffOf, err := updates.Cutoffs(ctx, source, now)
	if err != nil {
		return nil, err
	}

	updates.TakeDates(ctx, found, cutoffOf, updates.Dates{
		Branch: oldEnough, Tag: tagDate, Archive: archiveDate,
	})

	if unknown := updates.TakeFixes(ctx, found, knownVulnerabilities); unknown != nil {
		problems = append(problems, "which releases fix a known vulnerability is unknown, so "+
			"each waited for its age: "+unknown.Error())
	}

	return &lookups.LookedUp{
		Found: found, Problems: problems, InternalHosts: asked.InternalHosts(answers),
		Ignored: tokens.Ignored(), UnusedRoots: unusedRoots(ctx, asked.Registries()),
	}, nil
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

// answerOf returns what Renovate says when it is asked run, with the login that logins has
// to its registry, the token that tokens has to each of npmRegistries, those of it, and the
// login that ctx has to repository, a Git repository of it that wants one, if any.
func (p *Pins) answerOf(
	ctx context.Context, run *pinsrenovate.Run, logins *registryLogins,
	tokens *npmTokens, npmRegistries []string, repository string,
) pinsrenovate.Answer {
	source := core.NewDirectory().
		WithNewFile(pinsrenovate.ConfigFile, run.Config).
		WithNewFile(pinsrenovate.PackagesFile, run.Packages)

	tool := renovate.New(source)
	if p.GitHubToken != nil {
		tool = tool.WithGitHubToken(p.GitHubToken)
	}

	var answer pinsrenovate.Answer

	username, password, ok, err := logins.of(run.Registry)
	if err != nil {
		answer.Err = err

		return answer
	}

	if ok {
		tool = tool.WithLogin(run.Registry, username, password)
	}

	for _, address := range npmRegistries {
		token, known, tokenErr := tokens.secret(address)
		if tokenErr != nil {
			answer.Err = tokenErr

			return answer
		}

		if known {
			tool = tool.WithNpmToken(address, token)
		}
	}

	if username, password, ok, err = gitLoginsOf(ctx).login(ctx, repository); err != nil {
		answer.Err = err

		return answer
	}

	if ok {
		tool = tool.WithGitLogin(run.Registry, username, password)
	}

	if p.RegistryCertificates != nil {
		tool = tool.WithRegistryCertificates(p.RegistryCertificates)
	}

	// A marker names this host, so it may be at an internal address.
	looked := tool.WithInternalHost(run.Registry).Lookup()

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
// with the file it is written from, why rules leave it to something else, and the tag, as
// tags reads a repository's, of one that is a commit alone. tags reads none for a pin that
// is left to something else.
func renovatePins(
	ctx context.Context, source tree.Tree, rules *policy.Policy,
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

		if pins[i].Elsewhere = updates.Skips(rules, &marked[i]); pins[i].Elsewhere != "" {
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
