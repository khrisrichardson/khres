// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package discoverytest holds a Discovery, a collection among them, to the rules a
// plan rests on. discovery.Register checks only the form of one. One that breaks a
// rule gives a plan that leaves out a check, and nothing says so.
//
// Test is for the author of one, on files planted to exercise every rule, as
// testing/fstest.TestFS is for the author of a file system. Judge is for a repository
// that uses one, on its own files, and says which rules those exercise.
package discoverytest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A Rule is what a Discovery must hold to, in words that follow its name.
type Rule string

const (
	// Repeats is broken by a Discovery whose answer varies for the same files.
	Repeats Rule = "gives the same answer each time for the same files"
	// NamesReads is broken by one that finds something else, or fails, in the files
	// its From and Within name than in the whole tree: a check finds its files again
	// in those alone, so the plan and the check then see different ones. It is broken
	// too by one that reads, or asks for, a path neither names, whatever is there.
	NamesReads Rule = "finds the same in the files its From and Within name as in the whole tree"
	// ReportsUnreadable is broken by one that finds less when it can't read a file, or
	// can't learn whether it is there.
	ReportsUnreadable Rule = "fails when it can't read a file or list the files"
	// SelectsWithin is broken by one that finds something else when a file changes
	// that only its Within names, and that isn't among what it finds: no check is
	// selected for such a change.
	SelectsWithin Rule = "finds the same whatever a file holds that only its Within names, " +
		"unless that file is among those found"
	// MatchesExactly is broken by one that gives a path as it is where a pattern is
	// due, or as a pattern where an item's key is: a path may hold a character with a
	// meaning in a pattern.
	MatchesExactly Rule = "gives a file it finds as the pattern of that file alone, " +
		"and an item's key as its path"
	// HoldsItems is broken by a collection with an item that reads a file its Within
	// doesn't name: the item's check is never given that file.
	HoldsItems Rule = "names in its Within every file an item reads"
)

// plant says what a tree must hold for each rule to be exercised.
var plant = map[Rule]string{
	Repeats:           "a file it finds",
	NamesReads:        "a file it finds, and one that neither its From nor its Within names",
	ReportsUnreadable: "a file it finds, reads or asks for",
	SelectsWithin:     "a file that its Within names and its From doesn't",
	MatchesExactly:    "a file it finds whose path holds a pattern's character, such as [slug]",
	HoldsItems:        "an item",
}

// most is how many files of a tree Judge changes, or makes unreadable, one at a time
// for a rule, spread over those there are. Each is another run of the Discovery, and a
// repository may hold thousands.
const most = 10

// few is how many paths a finding names.
const few = 3

// every is the pattern of every file.
const every = "**"

// Verdict is what Judge finds.
type Verdict struct {
	// Broken says how each rule broken is broken.
	Broken map[Rule]string
	// Unexercised are the rules the tree holds nothing to judge by, sorted: Repeats is
	// among them when the Discovery finds no file. A rule
	// that says nothing of the Discovery, as HoldsItems of one that is no
	// collection, is not among them.
	Unexercised []Rule
}

// Test holds the Discovery registered for standsIn to every rule, on sources, which
// together must exercise each. Its error names each rule broken, and each that no
// source exercises with what to plant for it.
func Test(ctx context.Context, standsIn string, sources ...tree.Tree) error {
	registered := discovery.Registered()

	at := slices.IndexFunc(registered, func(d discovery.Discovery) bool {
		return d.StandsIn == standsIn
	})
	if at < 0 {
		return errors.Join(
			fmt.Errorf("%s: no Discovery is registered for it", standsIn),
			discovery.Unregistered([]string{standsIn}),
		)
	}

	return onAll(ctx, &registered[at], sources)
}

// onAll holds d to every rule on sources, as Test does.
func onAll(ctx context.Context, d *discovery.Discovery, sources []tree.Tree) error {
	if len(sources) == 0 {
		return fmt.Errorf("%s: no files to judge it on", d.StandsIn)
	}

	var broken []error

	unexercised := map[Rule]int{}

	for _, source := range sources {
		v, err := Judge(ctx, d, source)
		if err != nil {
			return err
		}

		for _, rule := range slices.Sorted(maps.Keys(v.Broken)) {
			broken = append(broken,
				fmt.Errorf("%s breaks the rule that it %s: %s", d.StandsIn, rule, v.Broken[rule]))
		}

		for _, rule := range v.Unexercised {
			unexercised[rule]++
		}
	}

	for _, rule := range slices.Sorted(maps.Keys(unexercised)) {
		if unexercised[rule] == len(sources) {
			broken = append(broken, fmt.Errorf("%s: nothing shows that it %s: plant %s",
				d.StandsIn, rule, plant[rule]))
		}
	}

	return errors.Join(broken...)
}

// Judge holds d to every rule on source. Its error is that d can't be judged there:
// source can't be read, or d finds nothing in it but an error. A d that breaks Repeats
// is judged by no other rule, since each compares two of its answers.
func Judge(ctx context.Context, d *discovery.Discovery, source tree.Tree) (Verdict, error) {
	j := &judge{
		Discovery: d, source: remember(source),
		broken: map[Rule]string{}, shown: map[Rule]bool{},
	}

	seen := &view{remembered: j.source}

	whole, err := j.answer(ctx, seen)
	if err != nil {
		return Verdict{}, fmt.Errorf("%s: %w", d.StandsIn, err)
	}

	j.whole = whole

	if j.files, err = j.source.Matching(ctx, []string{every}); err != nil {
		return Verdict{}, fmt.Errorf("%s: %w", d.StandsIn, err)
	}

	if len(whole.Found) > 0 {
		var among []string
		if among, err = j.source.Matching(ctx, whole.Found); err != nil {
			return Verdict{}, fmt.Errorf("%s: %w", d.StandsIn, err)
		}

		j.finds = len(among) > 0
	}

	if err := j.repeats(ctx); err != nil {
		return Verdict{}, fmt.Errorf("%s: %w", d.StandsIn, err)
	}

	if len(j.broken) > 0 {
		return Verdict{Broken: j.broken}, nil
	}

	for _, rule := range []func(context.Context) error{
		func(ctx context.Context) error { return j.namesReads(ctx, seen) },
		j.selectsWithin, j.matchesExactly, j.holdsItems,
	} {
		if err := rule(ctx); err != nil {
			return Verdict{}, fmt.Errorf("%s: %w", d.StandsIn, err)
		}
	}

	j.reportsUnreadable(ctx, seen)

	v := Verdict{Broken: j.broken}

	for _, rule := range slices.Sorted(maps.Keys(plant)) {
		if !j.shown[rule] && j.applies(rule) {
			v.Unexercised = append(v.Unexercised, rule)
		}
	}

	return v, nil
}

// judge is a Discovery as Judge judges it on source.
type judge struct {
	*discovery.Discovery

	source *remembered
	// all is whether its From and Within name every file, so none is unnamed.
	all   bool
	files []string
	whole answer
	// finds is whether a file is among what it finds: it may give a pattern that none
	// matches, as one does that always gives the same.
	finds  bool
	broken map[Rule]string
	shown  map[Rule]bool
}

// answer is all a Discovery says of a tree.
type answer struct {
	Found []string
	Held  map[string]string
	Items map[string][]string
}

// applies reports whether rule says anything of the Discovery.
func (j *judge) applies(rule Rule) bool {
	switch rule {
	case HoldsItems:
		return j.Items != nil
	case NamesReads:
		return !j.all
	case SelectsWithin:
		return slices.ContainsFunc(j.Within, func(p string) bool { return !slices.Contains(j.From, p) })
	case Repeats, ReportsUnreadable, MatchesExactly:
	}

	return true
}

// answer returns all the Discovery says of source.
func (j *judge) answer(ctx context.Context, source tree.Tree) (answer, error) {
	var (
		a   answer
		err error
	)

	if j.Items != nil {
		// Register makes a collection's Find of its Items, so they answer for both.
		if a.Items, err = j.Items(ctx, source); err != nil {
			return answer{}, err
		}

		for _, key := range items(a) {
			a.Found = append(a.Found, a.Items[key]...)
		}
	} else if a.Found, err = j.Find(ctx, source); err != nil {
		return answer{}, err
	}

	if j.Holds != nil {
		if a.Held, err = j.Holds(ctx, source, tree.EachPlain(a.Found)); err != nil {
			return answer{}, err
		}
	}

	return a, nil
}

// same reports whether a and b say the same. The order of what is found counts, since
// the last pattern to match a file decides whether it is read.
func (a answer) same(b answer) bool {
	return slices.Equal(a.Found, b.Found) && maps.Equal(a.Held, b.Held) &&
		maps.EqualFunc(a.Items, b.Items, slices.Equal[[]string])
}

// differs says how b differs from a.
func (a answer) differs(b answer) string {
	if !slices.Equal(a.Found, b.Found) {
		return fmt.Sprintf("found %q, then %q", only(a.Found, b.Found), only(b.Found, a.Found))
	}

	if !maps.Equal(a.Held, b.Held) {
		return "a file it finds holds something else"
	}

	return fmt.Sprintf("its items were %q, then %q", items(a), items(b))
}

// only returns the first few of those of a that b lacks, or of a when they hold the
// same in another order.
func only(a, b []string) []string {
	left := lacks(a, b)
	if len(left) == 0 && len(lacks(b, a)) == 0 {
		left = a
	}

	return left[:min(few, len(left))]
}

// lacks returns those of a that b lacks.
func lacks(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(s string) bool { return slices.Contains(b, s) })
}

// items returns the keys of a's items, sorted.
func items(a answer) []string { return slices.Sorted(maps.Keys(a.Items)) }

// repeats judges Repeats.
func (j *judge) repeats(ctx context.Context) error {
	const times = 5

	j.shown[Repeats] = j.finds

	for range times {
		again, err := j.answer(ctx, j.source)
		if err != nil {
			return err
		}

		if !j.whole.same(again) {
			j.broken[Repeats] = j.whole.differs(again)

			return nil
		}
	}

	return nil
}

// namesReads judges NamesReads, by what seen says the Discovery asked for too.
func (j *judge) namesReads(ctx context.Context, seen *view) error {
	patterns, err := j.resolved(ctx, slices.Concat(j.From, j.Within))
	if err != nil {
		return err
	}

	named, err := j.source.Matching(ctx, patterns)
	if err != nil {
		return err
	}

	// No Discovery names this file but as one of every file.
	const unknown = "discoverytest/no such file"

	matched, err := tree.Files{unknown: ""}.Matching(ctx, patterns)
	if err != nil {
		return err
	}

	j.all = len(matched) > 0

	j.shown[NamesReads] = j.finds && len(named) < len(j.files)

	cut, err := j.answer(ctx, hiding(j.source, j.files, func(file string) bool {
		_, ok := slices.BinarySearch(named, file)

		return !ok
	}))
	if err != nil {
		j.broken[NamesReads] = "in those it fails: " + err.Error()
	} else if !j.whole.same(cut) {
		j.broken[NamesReads] = j.whole.differs(cut)
	} else if beyond, err := unnamed(ctx, seen.asked, patterns); err != nil {
		return err
	} else if len(beyond) > 0 {
		j.broken[NamesReads] = fmt.Sprintf("it reads, or asks for, %q, which neither names",
			beyond[:min(few, len(beyond))])
	}

	return nil
}

// unnamed returns those of asked, paths with or without a file, that patterns don't
// name, sorted. The root is no file, and is always there.
func unnamed(ctx context.Context, asked map[string]bool, patterns []string) ([]string, error) {
	files := tree.Files{}

	for name := range asked {
		if name != "" {
			files[name] = ""
		}
	}

	named, err := files.Matching(ctx, patterns)
	if err != nil {
		return nil, err
	}

	return lacks(slices.Sorted(maps.Keys(files)), named), nil
}

// named returns the files of the tree that patterns name, sorted.
func (j *judge) named(ctx context.Context, patterns []string) ([]string, error) {
	resolved, err := j.resolved(ctx, patterns)
	if err != nil {
		return nil, err
	}

	return j.source.Matching(ctx, resolved)
}

// resolved returns patterns with what each stand-in among them finds, and reads to find
// it, in its place.
func (j *judge) resolved(ctx context.Context, patterns []string) ([]string, error) {
	found, err := discovery.Discover(ctx, j.source, patterns)
	if err != nil {
		return nil, err
	}

	return discovery.WithDiscovered(model.Files{Inputs: patterns}, found).Inputs, nil
}

// selectsWithin judges SelectsWithin: it takes each file away, and empties it.
func (j *judge) selectsWithin(ctx context.Context) error {
	if !j.applies(SelectsWithin) {
		return nil
	}

	from, err := j.named(ctx, j.From)
	if err != nil {
		return err
	}

	within, err := j.named(ctx, j.Within)
	if err != nil {
		return err
	}

	within = lacks(within, from)
	j.shown[SelectsWithin] = len(within) > 0

	for _, file := range spread(within) {
		for how, changed := range map[string]tree.Tree{
			"without":         hiding(j.source, j.files, func(f string) bool { return f == file }),
			"with nothing in": &view{remembered: j.source, emptied: file},
		} {
			after, err := j.answer(ctx, changed)
			if err != nil || j.whole.same(after) {
				continue // a tree it can't answer for fails the plan, which is seen
			}

			among, err := j.source.Matching(ctx, slices.Concat(j.whole.Found, after.Found))
			if err != nil {
				return err
			}

			if !slices.Contains(among, file) {
				j.broken[SelectsWithin] = fmt.Sprintf("%s %s, %s", how, file, j.whole.differs(after))
			}
		}
	}

	return nil
}

// matchesExactly judges MatchesExactly by each path of the tree with a character that
// has a meaning in a pattern.
func (j *judge) matchesExactly(ctx context.Context) error {
	files, err := j.source.Glob(ctx, every)
	if err != nil {
		return err
	}

	keys := items(j.whole)

	for _, file := range files {
		file = strings.TrimSuffix(file, "/")

		exact := tree.Exactly(file)
		if exact == file {
			continue
		}

		for _, p := range j.whole.Found {
			j.shown[MatchesExactly] = j.shown[MatchesExactly] || begins(p, exact)

			if begins(p, file) {
				j.shown[MatchesExactly] = true
				j.broken[MatchesExactly] = fmt.Sprintf("it gives %q, and the pattern of %q is %q",
					p, file, exact)
			}
		}

		if slices.ContainsFunc(keys, func(key string) bool { return begins(key, exact) }) {
			j.broken[MatchesExactly] = fmt.Sprintf("an item of %q is keyed by the pattern %q", file, exact)
		}
	}

	return nil
}

// begins reports whether p is at, or under, the text of at.
func begins(p, at string) bool { return p == at || strings.HasPrefix(p, at+"/") }

// holdsItems judges HoldsItems.
func (j *judge) holdsItems(ctx context.Context) error {
	if !j.applies(HoldsItems) {
		return nil
	}

	j.shown[HoldsItems] = len(j.whole.Items) > 0

	within, err := j.named(ctx, j.Within)
	if err != nil {
		return err
	}

	for _, key := range items(j.whole) {
		reads, err := j.source.Matching(ctx, j.whole.Items[key])
		if err != nil {
			return err
		}

		if beyond := lacks(reads, within); len(beyond) > 0 {
			j.broken[HoldsItems] = fmt.Sprintf("the item %q reads %q", key, beyond)

			return nil
		}
	}

	return nil
}

// reportsUnreadable judges ReportsUnreadable by what seen says the Discovery read.
func (j *judge) reportsUnreadable(ctx context.Context, seen *view) {
	// One that lists files and finds none may read those it would find, which no list shows.
	j.shown[ReportsUnreadable] = len(seen.read)+len(seen.asked) > 0 || seen.listed && j.finds

	read, asked := slices.Sorted(maps.Keys(seen.read)), slices.Sorted(maps.Keys(seen.asked))

	// Each list is spread by itself, so many files read don't crowd out those asked for.
	for _, file := range slices.Concat(spread(read), spread(lacks(asked, read))) {
		if _, err := j.answer(ctx, &view{remembered: j.source, unreadable: file}); err == nil {
			j.broken[ReportsUnreadable] = file + " can't be read, and it says nothing"

			return
		}
	}

	if seen.listed {
		if _, err := j.answer(ctx, &view{remembered: j.source, unlisted: true}); err == nil {
			j.broken[ReportsUnreadable] = "the files can't be listed, and it says nothing"
		}
	}
}

// spread returns files, or as many as most of them, spread over them.
func spread(files []string) []string {
	if len(files) <= most {
		return files
	}

	out := make([]string, most)
	for i := range out {
		out[i] = files[i*len(files)/most]
	}

	return out
}
