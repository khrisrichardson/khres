// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"maps"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// selected returns those of checks, what each check declares it reads, by its
// name, that change affects, sorted, as Checks says. code holds, by check, the
// patterns of the files it is built from. It reads change alone, through the
// tree package's ports, so which checks run is decided, and tested, with no
// Dagger in it.
func selected(
	ctx context.Context, change tree.Changes, checks ownership.Declarations,
	code map[string][]string,
) ([]Planned, error) {
	paths, err := change.Changed(ctx, nil, nil)
	if err != nil {
		return nil, err
	}

	var reads []string
	for _, f := range checks {
		reads = append(reads, f.Inputs...)
	}

	files := filesOf(paths)
	s := &selection{
		change: change, files: files, settings: settings{files: files},
		items: map[string][2]map[string][]string{}, unread: map[string]string{},
	}

	// What can't be told of the files after the change fails first, so what fails before it
	// is the fault of the files that were there.
	if err := s.read(ctx, 1, reads); err != nil {
		return nil, err
	}

	if err := s.read(ctx, 0, reads); err != nil {
		return repaired(slices.Sorted(maps.Keys(checks)), err), ctx.Err()
	}

	var out []Planned

	for _, name := range slices.Sorted(maps.Keys(checks)) {
		f := checks[name]

		affected, why, err := s.affectsCheck(name, &f, code[name])
		if err != nil {
			return nil, err
		}

		if affected {
			out = append(out, Planned{Name: name, Reasons: why})

			continue
		}

		if f.Collection == "" {
			continue
		}

		p, some, err := s.ofItems(ctx, name, f.Collection)
		if err != nil {
			return nil, err
		}

		if some {
			out = append(out, p)
		}
	}

	return out, nil
}

// repaired returns every check of names, planned since err keeps what was there before the
// change from being read.
func repaired(names []string, err error) []Planned {
	out := whole(names)
	for i := range out {
		out[i].Unread = err.Error()
	}

	return out
}

// selection is a change as the checks it affects are selected.
type selection struct {
	change tree.Changes
	// files are every file the change adds, modifies or removes. The directories that
	// come or go with them are left out: a pattern may take in a directory and leave
	// out the files in it, and Git holds no directory of its own.
	files []string
	// found and held hold, at each end of the change, before and after it,
	// what the discoveries find, and what a reader holds of the files those
	// with Holds find.
	found [2]map[string][]string
	held  [2]map[string]map[string]string
	// settings are what dagger.toml sets each module, at each end.
	settings settings
	// items holds, at each end, the items of each collection found so far.
	items map[string][2]map[string][]string
	// unread holds, by collection, why its items before the change could not be found.
	unread map[string]string
}

// read reads what decides which checks the change affects at one of its ends, 0 before it
// and 1 after: the settings, what the discoveries of reads find, and what is held of that.
func (s *selection) read(ctx context.Context, end int, reads []string) error {
	source := []tree.Tree{s.change.Before(), s.change.After()}[end]

	var err error
	if s.settings.ends[end], err = settingsOf(ctx, source); err != nil {
		return err
	}

	if s.found[end], err = discovery.Discover(ctx, source, reads); err != nil {
		return err
	}

	s.held[end], err = discovery.Held(ctx, source, reads)

	return err
}

// among returns the files of the change that patterns match, sorted.
func (s *selection) among(patterns []string) ([]string, error) {
	return tree.Select(s.files, patterns, nil)
}

// affectsCheck reports whether the change affects the check name, which declares f
// and is built from code: as Checks says, short of its items. When it does, it
// returns the files of the change among what the check reads, or of its code.
func (s *selection) affectsCheck(
	name string, f *model.Files, code []string,
) (affected bool, why []string, err error) {
	patterns := slices.Concat(discovery.WithFound(*f, s.found[0], s.found[1]).Read(), code)

	if why, err = s.among(patterns); err != nil {
		return false, nil, err
	}

	given, every := s.settings.given(name)
	why = slices.Concat(why, given)
	slices.Sort(why)
	why = slices.Compact(why)
	affected = f.History && len(s.files) > 0 || every || len(why) > 0 ||
		discovery.Refound(*f, s.found[0], s.found[1]) ||
		discovery.Reheld(*f, s.held[0], s.held[1])

	return affected, why, nil
}

// ofItems returns the check name, an item of each item of the collection kind
// names, narrowed to the items the change affects: whole when it affects every
// one. It reports whether the change affects any.
func (s *selection) ofItems(ctx context.Context, name, kind string) (Planned, bool, error) {
	keys, patterns, every, err := s.itemsAffected(ctx, kind)
	if err != nil || len(keys) == 0 {
		return Planned{}, false, err
	}

	why, err := s.among(patterns)
	if err != nil {
		return Planned{}, false, err
	}

	if every {
		keys = nil
	}

	return Planned{Name: name, Keys: keys, Reasons: why, Unread: s.unread[kind]}, true, nil
}

// itemsAffected returns the keys of the items of the collection kind names that
// the change affects, sorted, what those read at either end of it, and whether
// that is every item there is after it.
func (s *selection) itemsAffected(
	ctx context.Context, kind string,
) (keys, patterns []string, every bool, err error) {
	ends, err := s.itemsOf(ctx, kind)
	if err != nil {
		return nil, nil, false, err
	}

	return affectedItems(ctx, ends[0], ends[1],
		func(_ context.Context, patterns []string) (bool, error) {
			files, err := s.among(patterns)

			return len(files) > 0, err
		})
}

// itemsOf returns the items of the collection kind names at each end of the change, which
// it finds once. Those from before that can't be found leave every item one the change may
// have added.
func (s *selection) itemsOf(ctx context.Context, kind string) ([2]map[string][]string, error) {
	ends, ok := s.items[kind]
	if ok {
		return ends, nil
	}

	d, err := discovery.Collection(kind)
	if err != nil {
		return ends, err
	}

	if ends[1], err = d.Items(ctx, s.change.After()); err != nil {
		return ends, err
	}

	if ends[0], err = d.Items(ctx, s.change.Before()); err != nil {
		if ctx.Err() != nil {
			return ends, err
		}

		ends[0], s.unread[kind] = nil, err.Error()
	}

	s.items[kind] = ends

	return ends, nil
}

// affectedItems returns what itemsAffected does, given the items of a collection
// before a change and after it, each by its key with the patterns of what it
// reads, and affects, which reports whether the change touches any file
// patterns match. Only an item there is after the change is among the keys:
// dagger check fails for a key no item has.
func affectedItems(
	ctx context.Context, before, after map[string][]string,
	affects func(ctx context.Context, patterns []string) (bool, error),
) (keys, patterns []string, every bool, err error) {
	items := slices.Sorted(maps.Keys(after))
	hit := make([]bool, len(items))

	g, gctx := errgroup.WithContext(ctx)
	for i, key := range items {
		g.Go(func() error {
			was, ok := before[key]
			if !ok || !slices.Equal(was, after[key]) {
				hit[i] = true

				return nil
			}

			affected, rerr := affects(gctx, after[key])
			hit[i] = affected

			return rerr
		})
	}

	if werr := g.Wait(); werr != nil {
		return nil, nil, false, werr
	}

	for i, key := range items {
		if hit[i] {
			keys = append(keys, key)
			patterns = append(patterns, before[key]...)
			patterns = append(patterns, after[key]...)
		}
	}

	return keys, patterns, len(items) > 0 && len(keys) == len(items), nil
}
