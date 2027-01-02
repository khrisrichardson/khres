// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package discovery finds what each stand-in a Files reads stands for. Each
// stand-in is registered by the package that owns its concept, and the engine
// registers none. Resolve finds what a Files reads in place of each stand-in
// it reads. A collection, whose items are each a check of their own, is a
// Discovery too, registered the same way by the package that owns it, and
// Collection returns it by its name. A Discovery may exclude what other
// stand-ins find.
//
// It is the engine's model of discovery, with no Dagger in it: each Discovery
// reads a tree.Tree, and discovery/directory adapts it to Dagger's Workspace.
//
// It rests on tree and the declaration model alone.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A Discovery stands, among the patterns a Files reads, for files no pattern
// can name ahead of time, since other files name them: it finds them by
// reading those.
//
// A collection is a Discovery with Items: what it finds falls into items, each
// a check of its own, such as a lint for each Go module, so a change affects
// the items it affects, not the whole collection. A Files names one by its
// stand-in as its Collection. A collection sets Items, not Find: Register
// derives its Find from Items, the patterns of the files every item reads,
// so a Files that reads its stand-in among its Inputs reads every item's
// files.
type Discovery struct {
	// StandsIn is the pattern of a Files' Inputs the files found replace,
	// and, for a collection, the name a Files' Collection gives it. It is
	// scheme:name, as go:embed, or owner:name, as example.com/schemas:files, where the
	// owner is the path of the Go module or package that registers it. Two authors may
	// choose the same scheme, and no process can then have both, so a package meant for
	// other repositories names its owner.
	StandsIn string
	// From are the patterns of the files Find, or Items, reads.
	From []string
	// Within are the patterns of more files Find may read, which a Files
	// that reads StandsIn does not read for them: a change to one changes
	// what Find finds only where the file lies among what it finds, which
	// such a Files reads already. So a change that cannot affect a Files does
	// not select it.
	Within []string
	// Find returns the patterns of the files found in source, which holds at
	// least the files From and Within name. A file or a directory found is
	// given as tree.Exactly returns it, since its path may hold a character
	// with a meaning in a pattern.
	Find func(ctx context.Context, source tree.Tree) ([]string, error)
	// Holds, when it is set, returns what a reader holds of each file found,
	// by its path, given files, the paths of those Find returned, and source, as Find
	// had it: a part of the file that is all a reader reads of it. A change to
	// a file found then affects a reader only when it changes that part, and
	// Resolve hands a reader that part alone. When it is nil, a reader holds
	// each file found whole.
	Holds func(ctx context.Context, source tree.Tree, files []string) (map[string]string, error)
	// Items, when it is set, makes the Discovery a collection: it returns
	// each item of source, by its key, with the patterns of the files it
	// reads, as Find gives them; source holds at least the files From and
	// Within name. A key that is a path is the path itself, not its pattern.
	// Within then names every file an item may read: what each item reads
	// lies within it.
	Items func(ctx context.Context, source tree.Tree) (map[string][]string, error)
	// Optional is true for a Discovery whose files only accompany what a
	// reader examines and are never what it examines, as the files Go packages
	// embed, which most embed none of: finding none is not examining nothing,
	// so Resolve does not refuse a reader for it. A collection is never
	// optional, since its items are what each of its checks examines.
	Optional bool
	// Excluding are stand-ins whose finds are taken out of what this one
	// finds: each pattern it finds, and each item of a collection by its key,
	// that lies at or under one of theirs is dropped. Their From and Within
	// are read with this one's, since a change to them changes what it finds.
	// They are looked up when this one is read, not when it registers, so
	// packages may register in any order.
	Excluding []string
}

// standInPattern is the form of a stand-in, which no pattern of a file takes, so one no
// Discovery is registered for is never read as a pattern of files: scheme:name, or
// owner:name, where the owner is the path of a Go module or package, whose first element
// is a host.
var standInPattern = regexp.MustCompile(
	`^([a-z]+|[a-z0-9-]+(\.[a-z0-9-]+)+(/[A-Za-z0-9._~-]+)*):[a-z-]+$`)

// registry holds each registered Discovery by its stand-in, and invalid the
// error of each registration Register refused.
var (
	registry = map[string]Discovery{}
	invalid  []error
)

// Register makes d a Discovery a Files may read through its stand-in. The
// package that owns a concept registers its Discovery from its init, as a
// database/sql driver registers itself, so a process whose Files names the
// stand-in, by its owner's constant, imports the owner and so has it. It
// refuses a stand-in that is not of the form scheme:name or owner:name, one already
// registered, a Discovery that reads nothing or finds nothing, and a
// collection that sets Find, which Register derives from its Items; an init
// returns no error, so Unregistered reports each it refused.
func Register(d *Discovery) {
	if err := add(registry, d); err != nil {
		invalid = append(invalid, err)
	}
}

// add adds d to r, or returns why Register refuses it.
func add(r map[string]Discovery, d *Discovery) error {
	if !standInPattern.MatchString(d.StandsIn) {
		return fmt.Errorf("discovery: stand-in %q is not of the form scheme:name or owner:name",
			d.StandsIn)
	}

	if _, ok := r[d.StandsIn]; ok {
		return fmt.Errorf("discovery: %s is registered twice", d.StandsIn)
	}

	if d.Items != nil && d.Find != nil {
		return fmt.Errorf("discovery: collection %s sets Find, which its Items make", d.StandsIn)
	}

	if (d.Find == nil && d.Items == nil) || len(d.From) == 0 {
		return fmt.Errorf("discovery: %s reads nothing or finds nothing", d.StandsIn)
	}

	if d.Items != nil && d.Optional {
		return fmt.Errorf("discovery: collection %s is optional, but its items are what is examined",
			d.StandsIn)
	}

	added := *d
	if added.Items != nil {
		added.Find = every(added.Items)
	}

	r[d.StandsIn] = added

	return nil
}

// every returns the Find of the collection whose item finder is items: the
// patterns of the files every item reads, sorted.
func every(
	items func(ctx context.Context, source tree.Tree) (map[string][]string, error),
) func(ctx context.Context, source tree.Tree) ([]string, error) {
	return func(ctx context.Context, source tree.Tree) ([]string, error) {
		found, err := items(ctx, source)
		if err != nil {
			return nil, err
		}

		var out []string
		for _, patterns := range found {
			out = append(out, patterns...)
		}

		slices.Sort(out)

		return slices.Compact(out), nil
	}
}

// Collection returns the registered collection kind names, or an error when
// no package this process imports registers it.
func Collection(kind string) (Discovery, error) {
	if err := Unregistered([]string{kind}); err != nil {
		return Discovery{}, err
	}

	d, ok := lookup(kind)
	if !ok || d.Items == nil {
		return Discovery{}, fmt.Errorf("discovery: no collection is named %q", kind)
	}

	return d, nil
}

// lookup returns the registered Discovery of standIn as a reader uses it:
// with what the stand-ins it excludes find taken out of what it finds.
func lookup(standIn string) (Discovery, bool) {
	d, ok := registry[standIn]
	if !ok || len(d.Excluding) == 0 {
		return d, ok
	}

	return excluding(&d, registry), true
}

// Registered returns every registered Discovery, by its stand-in, in order.
func Registered() []Discovery {
	out := make([]Discovery, 0, len(registry))
	for _, k := range slices.Sorted(maps.Keys(registry)) {
		d, _ := lookup(k)
		out = append(out, d)
	}

	return out
}

// Unregistered returns an error naming each of reads that has the form of a
// stand-in but no registered Discovery: a Files that names one reads nothing
// through it until the package that owns it is imported. It returns too each
// registration Register refused.
func Unregistered(reads []string) error {
	var missing []string

	for _, r := range reads {
		if _, ok := registry[r]; !ok && standInPattern.MatchString(r) {
			missing = append(missing, r)
		}
	}

	if len(missing) == 0 {
		return errors.Join(invalid...)
	}

	slices.Sort(missing)

	return errors.Join(append(slices.Clone(invalid), fmt.Errorf(
		"%s: registered by no package this module imports; take a release of it that imports "+
			"the package that owns each, or run a module of your own that does",
		strings.Join(slices.Compact(missing), ", ")))...)
}

// Discover returns, by the pattern each stands in for, the files that the
// Discoveries among reads find in source, which holds the workspace's files.
func Discover(
	ctx context.Context, source tree.Tree, reads []string,
) (map[string][]string, error) {
	if err := Unregistered(reads); err != nil {
		return nil, err
	}

	found := map[string][]string{}

	registered := Registered()
	for i := range registered {
		d := &registered[i]
		if !slices.Contains(reads, d.StandsIn) {
			continue
		}

		patterns, err := d.Find(ctx, source)
		if err != nil {
			return nil, err
		}

		found[d.StandsIn] = patterns
	}

	return found, nil
}

// once returns patterns, each once, where it comes last: the last pattern to match a
// file decides whether it is read, so their order holds, and an earlier one that is
// repeated decides nothing.
func once(patterns []string) []string {
	out := make([]string, 0, len(patterns))
	seen := map[string]bool{}

	for _, p := range slices.Backward(patterns) {
		if !seen[p] {
			seen[p] = true

			out = append(out, p)
		}
	}

	slices.Reverse(out)

	return out
}

// WithDiscovered returns f with each pattern it reads that found holds
// replaced by what found holds for it, as Discover returns it, and with the
// patterns of the files its Discovery reads to find them: a change to those,
// such as a kustomization removed, changes what is found. Those come first, so
// a pattern of f that leaves files out leaves them out of those too.
func WithDiscovered(f model.Files, found map[string][]string) model.Files {
	var from []string

	reads := make([]string, 0, len(f.Inputs))
	for _, r := range f.Inputs {
		patterns, ok := found[r]
		if !ok {
			reads = append(reads, r)

			continue
		}

		reads = append(reads, patterns...)

		if d, ok := lookup(r); ok {
			from = append(from, d.From...)
		}
	}

	f.Inputs = once(slices.Concat(from, reads))

	return f
}

// WithFound returns f with each pattern it reads that a Discovery stands in
// for replaced by what any of found holds for it, each as Discover returns it
// for one tree: the files f reads in any of those trees. Unlike WithDiscovered,
// it adds nothing of what the Discovery reads to find them; Refound says
// whether that changed what it finds.
func WithFound(f model.Files, found ...map[string][]string) model.Files {
	reads := make([]string, 0, len(f.Inputs))
	for _, r := range f.Inputs {
		if holding(r) {
			continue
		}

		if _, ok := registry[r]; !ok {
			reads = append(reads, r)

			continue
		}

		for _, m := range found {
			reads = append(reads, m[r]...)
		}
	}

	f.Inputs = once(reads)

	return f
}

// Refound reports whether a Discovery that f reads finds something different
// in before than in after, each as Discover returns it for one tree: a file
// that became, or stopped being, one f reads.
func Refound(f model.Files, before, after map[string][]string) bool {
	for _, r := range f.Inputs {
		if !slices.Equal(before[r], after[r]) {
			return true
		}
	}

	return false
}

// Resolve returns what f reads once each Discovery it reads has found its
// files, each in the tree source returns for what the Discovery reads: whole,
// f with what each Discovery without Holds finds in place of its stand-in, as
// WithDiscovered puts it, and with no stand-in of one with Holds; and held,
// what a reader holds of each file a Discovery with Holds finds, by its path.
//
// It refuses f when a Discovery it reads finds nothing, unless the Discovery
// is Optional, naming each such stand-in: what reads it would examine nothing,
// and pass. A workspace with nothing for a function to examine leaves the
// function out of what it runs, rather than running it to pass.
func Resolve(
	ctx context.Context, f model.Files, source func(model.Files) tree.Tree,
) (whole model.Files, held map[string]string, err error) {
	if err := Unregistered(f.Inputs); err != nil {
		return model.Files{}, nil, err
	}

	found := map[string][]string{}
	held = map[string]string{}

	var empty []string

	registered := Registered()
	for i := range registered {
		d := &registered[i]
		if !slices.Contains(f.Inputs, d.StandsIn) {
			continue
		}

		files := source(model.Files{Inputs: slices.Concat(d.From, d.Within)})

		patterns, err := d.Find(ctx, files)
		if err != nil {
			return model.Files{}, nil, err
		}

		if !d.Optional && len(patterns) == 0 {
			empty = append(empty, d.StandsIn)
		}

		if d.Holds == nil {
			found[d.StandsIn] = patterns

			continue
		}

		parts, err := d.Holds(ctx, files, tree.EachPlain(patterns))
		if err != nil {
			return model.Files{}, nil, err
		}

		maps.Copy(held, parts)
	}

	if len(empty) > 0 {
		return model.Files{}, nil, &ExaminedNothingError{StandIns: empty}
	}

	whole = f
	whole.Inputs = slices.DeleteFunc(slices.Clone(f.Inputs), holding)

	return WithDiscovered(whole, found), held, nil
}

// ExaminedNothingError is Resolve's refusal of a Files whose Discoveries found
// nothing: StandIns are their stand-ins, in order.
type ExaminedNothingError struct {
	StandIns []string
}

func (e *ExaminedNothingError) Error() string {
	return fmt.Sprintf("%s found nothing, so this would examine nothing and pass: "+
		"leave it out of what this workspace runs, or give it something to examine",
		strings.Join(e.StandIns, ", "))
}
