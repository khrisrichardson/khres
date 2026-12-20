// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/collection"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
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
// items, Keys holds the keys of the items the change reaches, sorted,
// and is nil when it reaches every one. Why holds the paths of the change that
// woke it, sorted: those among what it reads, or of its code, or of the
// items it reaches. It is empty for a check that reads the Git history, which
// every change reaches.
type Planned struct {
	Name string
	Keys []string
	Why  []string
}

// Checks returns the checks of ws that change reaches, sorted, as a change
// wakes a generator: through what each declares it reads, or the files it is
// built from. What a Discovery finds counts as read at both ends of change, and
// a change to what it reads to find them reaches a check only when it finds
// something different: a YAML file that is not a cluster template reaches no
// check of the templates, though finding them reads every one. Of the files a
// Discovery with Holds finds, a change reaches a check only when it changes
// what the check holds of them: an edit to a YAML file that leaves its pins
// alone reaches no check of the pins. Every change reaches a check that reads
// the Git history, since a change is a commit, or one to come. A change to what
// every item of a collection reads, or to the code of its module, reaches
// each item; otherwise one reaches an item that is new, gone, reads other
// files than before, or reads a file it changes. With all, change is ignored
// and every check is returned. The checks, and the code each is built from,
// are those ws declares now; what the discoveries find after change is found
// in change's own After, so a change the workspace has moved on from, such as
// a commit of its history, is judged by what it changed, not by what changed
// since. A check covered names is left out, as uncovered says.
func Checks(
	ctx context.Context, ws *core.Workspace, change *core.Changeset, all bool, covered []string,
) ([]Planned, error) {
	l := &live{ws: ws}

	checks, err := l.checks(ctx, covered)
	if err != nil {
		return nil, err
	}

	if all {
		return whole(slices.Sorted(maps.Keys(checks))), nil
	}

	return l.planned(ctx, change, checks)
}

// checks returns what each check of the workspace declares it reads, by its
// name, but those covered names, as uncovered says.
func (l *live) checks(ctx context.Context, covered []string) (ownership.Declarations, error) {
	checks, err := directory.Checks(ctx, l.source(), l.ws.Artifacts())
	if err != nil {
		return nil, err
	}

	err = uncovered(checks, covered)
	if err != nil {
		return nil, err
	}

	return checks, nil
}

// planned returns those of checks, what each check declares it reads, by its
// name, that change reaches, sorted, as Checks says.
func (l *live) planned(
	ctx context.Context, change *core.Changeset, checks ownership.Declarations,
) ([]Planned, error) {
	now := l.source()
	names := slices.Sorted(maps.Keys(checks))

	code, err := directory.Code(ctx, now, names)
	if err != nil {
		return nil, err
	}

	after := change.After()

	var reads []string
	for _, f := range checks {
		reads = append(reads, f.Inputs...)
	}

	found, err := discovery.Discover(ctx, treedirectory.Tree{Directory: after}, reads)
	if err != nil {
		return nil, err
	}

	at, err := endsOf(ctx, change, after, reads, found)
	if err != nil {
		return nil, err
	}

	empty, err := change.IsEmpty(ctx)
	if err != nil {
		return nil, err
	}

	var out []Planned

	m := &collections{l: l, change: change, now: after, found: map[string][2]map[string][]string{}}

	for _, name := range names {
		f := checks[name]

		var (
			reached bool
			why     []string
		)
		if reached, why, err = l.reachesCheck(ctx, change, &f, code[name], at, empty); err != nil {
			return nil, err
		}

		switch {
		case reached:
			out = append(out, Planned{Name: name, Why: why})
		case f.Collection != "":
			var (
				p    Planned
				some bool
			)
			if p, some, err = m.planned(ctx, name, f.Collection); err != nil {
				return nil, err
			}

			if some {
				out = append(out, p)
			}
		}
	}

	return out, nil
}

// twoEnds holds, at each end of a change, before and after it, what the
// discoveries find, and what a reader holds of the files those with Holds find.
type twoEnds struct {
	found [2]map[string][]string
	held  [2]map[string]map[string]string
}

// endsOf returns what the discoveries among reads find at each end of change,
// given found, what they find in now, the tree after it, and what a reader
// holds of the files those with Holds find.
func endsOf(
	ctx context.Context, change *core.Changeset, now *core.Directory, reads []string,
	found map[string][]string,
) (twoEnds, error) {
	before, err := discovery.Discover(ctx, treedirectory.Tree{Directory: change.Before()}, reads)
	if err != nil {
		return twoEnds{}, err
	}

	heldBefore, err := discovery.Held(ctx, treedirectory.Tree{Directory: change.Before()}, reads)
	if err != nil {
		return twoEnds{}, err
	}

	heldNow, err := discovery.Held(ctx, treedirectory.Tree{Directory: now}, reads)
	if err != nil {
		return twoEnds{}, err
	}

	return twoEnds{
		found: [2]map[string][]string{before, found},
		held:  [2]map[string]map[string]string{heldBefore, heldNow},
	}, nil
}

// reachesCheck reports whether change, empty or not, reaches the check that
// declares f and is built from code, with what the discoveries find at each
// end of change in at: as Checks says, short of its items. When it does, it
// returns the paths of change among what the check reads, or of its code.
func (l *live) reachesCheck(
	ctx context.Context, change *core.Changeset, f *model.Files, code []string,
	at twoEnds, empty bool,
) (reached bool, why []string, err error) {
	found := at.found
	reached = f.History && !empty || discovery.Refound(*f, found[0], found[1]) ||
		discovery.Reheld(*f, at.held[0], at.held[1])

	patterns := slices.Concat(discovery.WithFound(*f, found[0], found[1]).Read(), code)
	if !reached {
		if reached, err = l.Reaches(ctx, change, patterns); !reached || err != nil {
			return false, nil, err
		}
	}

	why, err = l.paths(ctx, change, patterns)

	return true, why, err
}

// paths returns the files of change among patterns, sorted. A directory added
// is listed as well as the files in it, which say more, so it is left out.
func (l *live) paths(
	ctx context.Context, change *core.Changeset, patterns []string,
) ([]string, error) {
	paths, err := l.Changed(ctx, change.Filter(core.ChangesetFilterOpts{Include: patterns}))
	if err != nil {
		return nil, err
	}

	paths = slices.DeleteFunc(paths, func(p string) bool { return strings.HasSuffix(p, "/") })
	slices.Sort(paths)

	return paths, nil
}

// Network returns the checks of ws whose verdict follows the network, those
// whose declared Files say Network, such as one that reads a vulnerability
// database, sorted: what they report changes with no change here, so a run on
// a schedule, not a change, is what finds it changed. A check covered names is
// left out, as uncovered says.
func Network(ctx context.Context, ws *core.Workspace, covered []string) ([]Planned, error) {
	l := &live{ws: ws}

	checks, err := directory.Checks(ctx, l.source(), ws.Artifacts())
	if err != nil {
		return nil, err
	}

	err = uncovered(checks, covered)
	if err != nil {
		return nil, err
	}

	return whole(networkChecks(checks)), nil
}

// uncovered deletes from checks each check covered names: one whose analysis
// another workflow of the repository runs in CI already, such as one that
// uploads its results to code scanning. Which those are is the repository's
// CI configuration, so the repository names them. CI runs that workflow, so a
// job of its own would run the same analysis twice, and a local dagger check
// still runs it, to fail before a push. It fails on a name that is no check,
// so a check renamed is not run twice unnoticed.
func uncovered(checks ownership.Declarations, covered []string) error {
	var errs []error

	for _, name := range covered {
		if _, ok := checks[name]; !ok {
			errs = append(errs, fmt.Errorf("covered names %s, which is no check", name))
		}

		delete(checks, name)
	}

	return errors.Join(errs...)
}

// networkChecks returns the names of the checks whose Files say Network,
// sorted.
func networkChecks(checks ownership.Declarations) []string {
	var names []string

	for name, f := range checks {
		if f.Network {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}

// whole returns each check of names, every item included.
func whole(names []string) []Planned {
	out := make([]Planned, 0, len(names))
	for _, name := range names {
		out = append(out, Planned{Name: name})
	}

	return out
}

// collections finds which items of a collection a change reaches, finding each
// collection's items once, at both ends of the change.
type collections struct {
	l      *live
	change *core.Changeset
	now    *core.Directory
	found  map[string][2]map[string][]string
}

// planned returns the check name, an item of each item of the collection
// kind names, narrowed to the items the change reaches: whole when it
// reaches every one. It reports whether the change reaches any.
func (m *collections) planned(ctx context.Context, name, kind string) (Planned, bool, error) {
	keys, patterns, every, err := m.reached(ctx, kind)
	if err != nil || len(keys) == 0 {
		return Planned{}, false, err
	}

	why, err := m.l.paths(ctx, m.change, patterns)
	if err != nil {
		return Planned{}, false, err
	}

	if every {
		return Planned{Name: name, Why: why}, true, nil
	}

	return Planned{Name: name, Keys: keys, Why: why}, true, nil
}

// reached returns the keys of the items of the collection kind names that
// the change reaches, sorted, what those read at either end of it, and
// whether that is every item.
func (m *collections) reached(
	ctx context.Context, kind string,
) (keys, patterns []string, every bool, err error) {
	ends, ok := m.found[kind]
	if !ok {
		if ends[0], err = collection.Find(ctx, m.change.Before(), kind); err != nil {
			return nil, nil, false, err
		}

		if ends[1], err = collection.Find(ctx, m.now, kind); err != nil {
			return nil, nil, false, err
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

			reached, rerr := m.l.Reaches(gctx, m.change, is)
			hit[i] = reached

			return rerr
		})
	}

	if werr := g.Wait(); werr != nil {
		return nil, nil, false, werr
	}

	var out []string

	for i, key := range keys {
		if hit[i] {
			out = append(out, key)
			patterns = append(patterns, before[key]...)
			patterns = append(patterns, after[key]...)
		}
	}

	return out, patterns, len(keys) > 0 && len(out) == len(keys), nil
}
