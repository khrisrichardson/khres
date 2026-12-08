// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"context"
	"maps"
	"slices"

	"dagger.io/dagger/core"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/declared"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/discover"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/members"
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

// A Planned is a check a change reaches. For the check of a collection's
// members, Members holds the keys of the members the change reaches, sorted,
// and is nil when it reaches every one.
type Planned struct {
	Name    string
	Members []string
}

// Checks returns the checks of ws that change reaches, sorted, as
// a change wakes a generator: through what each declares it reads, or the
// files it is built from. What a Discovery finds counts as read at both ends
// of change, and a change to what it reads to find them reaches a check only
// when it finds something different: a YAML file that is not a cluster
// template reaches no check of the templates, though finding them reads every
// one. Every change reaches a check that reads the Git history, since a change
// is a commit, or one to come. A change to what every member of a collection
// reads, or to the code of its module, reaches each member; otherwise one
// reaches a member that is new, gone, reads other files than before, or reads
// a file it changes. With all, change is ignored and every check is returned.
func Checks(
	ctx context.Context, ws *core.Workspace, change *core.Changeset, all bool,
) ([]Planned, error) {
	l := &live{ws: ws}
	source := l.source()
	checks, err := declared.Checks(ctx, source, ws.Artifacts())
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(checks))
	if all {
		return whole(names), nil
	}
	var reads []string
	for _, f := range checks {
		reads = append(reads, f.Reads...)
	}
	found, err := discover.Discover(ctx, source, append(reads, workspace.GoEmbeds))
	if err != nil {
		return nil, err
	}
	before, err := discover.Discover(ctx, change.Before(), reads)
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
	var out []Planned
	m := &collections{l: l, change: change, now: source, found: map[string][2]map[string][]string{}}
	ends := [2]map[string][]string{before, found}
	for _, name := range names {
		f := checks[name]
		var reached bool
		if reached, err = l.reachesCheck(ctx, change, &f, code[name], ends, empty); err != nil {
			return nil, err
		}
		switch {
		case reached:
			out = append(out, Planned{Name: name})
		case f.Members != "":
			var p Planned
			var some bool
			if p, some, err = m.planned(ctx, name, f.Members); err != nil {
				return nil, err
			}
			if some {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// reachesCheck reports whether change, empty or not, reaches the check that
// declares f and is built from code, with what the discoveries find at each
// end of change in found: as Checks says, short of its members.
func (l *live) reachesCheck(
	ctx context.Context, change *core.Changeset, f *workspace.Files, code []string,
	found [2]map[string][]string, empty bool,
) (bool, error) {
	if f.History && !empty || discover.Refound(*f, found[0], found[1]) {
		return true, nil
	}
	reads := discover.WithFound(*f, found[0], found[1]).Read()
	return l.reaches(ctx, change, slices.Concat(reads, code))
}

// whole returns each check of names, every member included.
func whole(names []string) []Planned {
	out := make([]Planned, 0, len(names))
	for _, name := range names {
		out = append(out, Planned{Name: name})
	}
	return out
}

// collections finds which members of a collection a change reaches, finding each
// collection's members once, at both ends of the change.
type collections struct {
	l      *live
	change *core.Changeset
	now    *core.Directory
	found  map[string][2]map[string][]string
}

// planned returns the check name, a member of each member of the collection
// kind names, narrowed to the members the change reaches: whole when it
// reaches every one. It reports whether the change reaches any.
func (m *collections) planned(ctx context.Context, name, kind string) (Planned, bool, error) {
	keys, every, err := m.reached(ctx, kind)
	switch {
	case err != nil:
		return Planned{}, false, err
	case every:
		return Planned{Name: name}, true, nil
	}
	return Planned{Name: name, Members: keys}, len(keys) > 0, nil
}

// reached returns the keys of the members of the collection kind names that
// the change reaches, sorted, and whether that is every member.
func (m *collections) reached(
	ctx context.Context, kind string,
) (keys []string, every bool, err error) {
	ends, ok := m.found[kind]
	if !ok {
		if ends[0], err = members.Find(ctx, m.change.Before(), kind); err != nil {
			return nil, false, err
		}
		if ends[1], err = members.Find(ctx, m.now, kind); err != nil {
			return nil, false, err
		}
		m.found[kind] = ends
	}
	before, after := ends[0], ends[1]
	keys = slices.Sorted(maps.Keys(after))
	for key := range before {
		if _, ok := after[key]; !ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	hit := make([]bool, len(keys))
	g, gctx := errgroup.WithContext(ctx)
	for i, key := range keys {
		g.Go(func() error {
			was, is := before[key], after[key]
			if was == nil || is == nil || !slices.Equal(was, is) {
				hit[i] = true
				return nil
			}
			reached, rerr := m.l.reaches(gctx, m.change, is)
			hit[i] = reached
			return rerr
		})
	}
	if werr := g.Wait(); werr != nil {
		return nil, false, werr
	}
	var out []string
	for i, key := range keys {
		if hit[i] {
			out = append(out, key)
		}
	}
	return out, len(keys) > 0 && len(out) == len(keys), nil
}
