// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"maps"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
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

// A Planned is a check a change affects. For the check of a collection's
// items, Keys holds the keys of the items the change affects, sorted,
// and is nil when it affects every one. Reasons holds the paths of the change that
// affected it, sorted: those among what it reads, or of its code, or of the
// items it affects. It is empty for a check that every change affects, as one that
// reads the Git history, or that a setting gives what another module makes.
type Planned struct {
	Name    string
	Keys    []string
	Reasons []string
	// Unread, when set, is why the files from before the change can't tell what it
	// affects, so the check is planned, and whole.
	Unread string
}

// Checks returns the checks of ws that change affects, sorted, as a change
// affects a generator: through what each declares it reads, or the files it is
// built from, to which a check adds those of the modules it uses as clients,
// and what the settings of its module give it: a change to one, or to a file
// at a path that one is, affects each check of the module.
// What a Discovery finds counts as read at both ends of change, and
// a change to what it reads to find them affects a check only when it finds
// something different: a YAML file that is not a cluster template affects no
// check of the templates, though finding them reads every one. Of the files a
// Discovery with Holds finds, a change affects a check only when it changes
// what the check holds of them: an edit to a YAML file that leaves its pins
// alone affects no check of the pins. Every change affects a check that reads
// the Git history, since a change is a commit, or one to come. A change to what
// every item of a collection reads, or to the code of its module, affects each
// item; otherwise one affects an item that is new, reads other files than
// before, or reads a file it changes. An item it removes has nothing left to
// check, so a change that only removes items affects none of the others, and
// one that affects every item left affects the check whole. One that removes
// the last item fails here, as the checks are listed: a collection refuses to
// have none, and says to leave its check out of what the workspace runs. When
// the files from before change can't be read, as when it repairs a dagger.toml,
// it affects each check they would decide, which is every one but for a
// collection's own files; those after it must be readable. With
// all, change is ignored and every check is returned. The checks, and the code
// each is built from, are those ws declares now; what the discoveries find
// after change is found in change's own After, so a change the workspace has
// moved on from, such as a commit of its history, is judged by what it changed,
// not by what changed since.
func Checks(
	ctx context.Context, ws *core.Workspace, change *core.Changeset, all bool,
) ([]Planned, error) {
	l := &live{ws: ws}

	checks, err := l.checks(ctx)
	if err != nil {
		return nil, err
	}

	if all {
		return whole(slices.Sorted(maps.Keys(checks))), nil
	}

	return l.planned(ctx, change, checks)
}

// checks returns what each check of the workspace declares it reads, by its
// name.
func (l *live) checks(ctx context.Context) (ownership.Declarations, error) {
	return directory.Checks(ctx, l.source(), l.ws.Artifacts())
}

// planned returns those of checks, what each check declares it reads, by its
// name, that change affects, sorted, as Checks says.
func (l *live) planned(
	ctx context.Context, change *core.Changeset, checks ownership.Declarations,
) ([]Planned, error) {
	code, err := directory.CheckCode(ctx, l.source(), slices.Sorted(maps.Keys(checks)))
	if err != nil {
		return nil, err
	}

	return selected(ctx, treedirectory.Changes{Changeset: change}, checks, code)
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

	return filesOf(paths), nil
}

// filesOf returns the files among paths, sorted: those with no trailing slash.
func filesOf(paths []string) []string {
	files := slices.DeleteFunc(slices.Clone(paths), func(p string) bool {
		return strings.HasSuffix(p, "/")
	})
	slices.Sort(files)

	return files
}

// Network returns the checks of ws whose verdict follows the network, those
// whose declared Files say Network, such as one that reads a vulnerability
// database, sorted: what they report changes with no change here, so a run on
// a schedule, not a change, is what finds it changed.
func Network(ctx context.Context, ws *core.Workspace) ([]Planned, error) {
	l := &live{ws: ws}

	checks, err := directory.Checks(ctx, l.source(), ws.Artifacts())
	if err != nil {
		return nil, err
	}

	return whole(networkChecks(checks)), nil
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
