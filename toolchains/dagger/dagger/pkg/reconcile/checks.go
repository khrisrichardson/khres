// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"context"
	"maps"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/declared"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// Since returns the change from base, a commit of the checkout's history such
// as a pull request's base, to the files of ws as they stand, its uncommitted
// changes among them, by git's rules, as Uncommitted counts them: a file git
// ignores, or an empty directory, which git cannot hold, is no change.
func Since(ws *core.Workspace, base string) *core.Changeset {
	git := ws.Git()
	now := git.Head().Tree(core.GitRefTreeOpts{DiscardGitDir: true}).WithChanges(git.Uncommitted())
	then := git.Head().AsRepository().Commit(base).Tree(core.GitCommitTreeOpts{DiscardGitDir: true})
	return now.Changes(then)
}

// Checks returns the names of the checks of ws that change reaches, sorted, as
// a change wakes a generator: through what each declares it reads, or the
// files it is built from. What a Discovery finds counts as read at both ends
// of change, and a change to what it reads to find them reaches a check only
// when it finds something different: a YAML file that is not a cluster
// template reaches no check of the templates, though finding them reads every
// one. Every change reaches a check that reads the Git history, since a change
// is a commit, or one to come. With all, change is ignored and every check is
// returned.
func Checks(
	ctx context.Context, ws *core.Workspace, change *core.Changeset, all bool,
) ([]string, error) {
	l := &live{ws: ws}
	source := l.source()
	checks, err := declared.Checks(ctx, source, ws.Artifacts())
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(checks))
	if all {
		return names, nil
	}
	var reads []string
	for _, f := range checks {
		reads = append(reads, f.Reads...)
	}
	found, err := workspace.Discover(ctx, source, append(reads, workspace.GoEmbeds))
	if err != nil {
		return nil, err
	}
	before, err := workspace.Discover(ctx, change.Before(), reads)
	if err != nil {
		return nil, err
	}
	code, err := declared.Code(ctx, source, names, found[workspace.GoEmbeds])
	if err != nil {
		return nil, err
	}
	empty, err := change.IsEmpty(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range names {
		reached := checks[name].History && !empty
		reached = reached || checks[name].Refound(before, found)
		if !reached {
			reached, err = l.reaches(ctx, change,
				slices.Concat(checks[name].WithFound(before, found).Read(), code[name]))
			if err != nil {
				return nil, err
			}
		}
		if reached {
			out = append(out, name)
		}
	}
	return out, nil
}
