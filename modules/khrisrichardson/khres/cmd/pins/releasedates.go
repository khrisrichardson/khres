// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"dagger.io/dagger/core"

	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// maxBranchCommits is how many commits of a branch are read for one old enough.
const maxBranchCommits = 1000

// oldEnough returns the newest commit that was committed by cutoff among those of the Git
// repository at address from offered back to pinned, by their first parents, and when it
// was. When none was, it returns no commit, and when offered was committed. A committer
// writes their own time, so it can be forged.
func oldEnough(
	ctx context.Context, address, offered, pinned string, cutoff time.Time,
) (commit string, at time.Time, err error) {
	repo, err := gitRepository(ctx, address)
	if err != nil {
		return "", time.Time{}, err
	}

	log, err := repo.Ref(offered).Log(ctx, core.GitRefLogOpts{
		Base: repo.Ref(pinned), Limit: maxBranchCommits,
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("read the commits of %s since %s: %w", address, pinned, err)
	}

	if len(log) >= maxBranchCommits {
		return "", time.Time{}, fmt.Errorf("%s has %d commits or more since %s", address,
			maxBranchCommits, pinned)
	}

	next := offered

	var head time.Time

	for i := range log {
		sha, err := log[i].SHA(ctx)
		if err != nil {
			return "", time.Time{}, fmt.Errorf("read a commit of %s: %w", address, err)
		}

		if sha != next {
			continue
		}

		committed, parents, err := committedAt(ctx, &log[i])
		if err != nil {
			return "", time.Time{}, fmt.Errorf("read commit %s of %s: %w", sha, address, err)
		}

		switch {
		case !committed.After(cutoff):
			return sha, committed, nil
		case head.IsZero():
			head = committed
		}

		if len(parents) == 0 {
			break
		}

		next = parents[0]
	}

	return "", head, nil
}

// tagDate returns when the commit that tag names in the Git repository at address was
// committed. A committer writes their own time, so it can be forged.
func tagDate(ctx context.Context, address, tag string) (time.Time, error) {
	repo, err := gitRepository(ctx, address)
	if err != nil {
		return time.Time{}, err
	}

	log, err := repo.Tag(tag).Log(ctx, core.GitRefLogOpts{Limit: 1})
	if err != nil {
		return time.Time{}, fmt.Errorf("read the commit of tag %s of %s: %w", tag, address, err)
	}

	if len(log) == 0 {
		return time.Time{}, fmt.Errorf("tag %s of %s names no commit", tag, address)
	}

	at, _, err := committedAt(ctx, &log[0])

	return at, err
}

// committedAt returns when commit was committed, and its parents.
func committedAt(ctx context.Context, commit *core.GitCommit) (time.Time, []string, error) {
	date, err := commit.CommittedDate(ctx)
	if err != nil {
		return time.Time{}, nil, err
	}

	at, err := time.Parse(time.RFC3339, date)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("read its date: %w", err)
	}

	parents, err := commit.ParentSHAs(ctx)

	return at, parents, err
}

// archiveDate returns when the archive at address was published at version, or the zero
// time when no package registers how its host dates one.
func archiveDate(ctx context.Context, address, version string) (time.Time, error) {
	at, err := url.Parse(address)
	if err != nil {
		return time.Time{}, fmt.Errorf("read an archive's address: %w", err)
	}

	read, ok := pinsapply.RegisteredArchiveDates()[at.Host]
	if !ok {
		return time.Time{}, nil
	}

	return read(ctx, address, version)
}
