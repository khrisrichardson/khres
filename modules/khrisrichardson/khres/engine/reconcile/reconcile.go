// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package reconcile brings what generators write up to date with a change to
// the workspace, as COSI's controllers reconcile resources: a change affects
// each generator that reads what it changed, or whose code it changed, its own
// or that of a module it uses as a client, or that a setting gives what it changed;
// the changes those make affect the next, until no generator changes anything.
//
// The generators declare what they read and write, in their model.Files, so
// the order they run in follows from the declarations rather than from a list:
// a generator that writes a file another reads, or is built from, runs first,
// since the other's output depends on it. Generators of which none writes for
// another run at once, each against the workspace as it stands, and their
// changes apply in turn; should two change the same file, the later runs again
// on the result, so a reconcile settles where running them one at a time
// would.
//
// Generators may be built from each other through their clients, as one that
// writes a module's bindings is from the module that pins what they are of, and
// no order puts each after the other. None is needed: a change to a client
// affects what uses it, whatever ran first, so when nothing is left to run, each
// generator last ran on what its clients are now. So a loop through a client is
// not refused, as one of modules each built from what the other writes whole
// is. Its generators run one at a time, since two that ran at once, each on
// what the other wrote before, could change places for ever.
//
// It imports no Dagger SDK: it runs generators through a State, which an
// adapter implements over a workspace that runs them.
//
// A generator that fails, as one may on a workspace another has yet to bring
// up to date, runs again when a change affects it, as a controller is queued
// again; the reconcile fails only for a generator whose last run failed. A
// change a generator's declaration does not allow fails it at once.
//
// Once none is left to run, each generator whose last run changed the workspace runs
// again, on what that run wrote. One that changes it then reads its own output, as one
// that adds a line to its file does, and the reconcile fails: the generator's stale check
// would, on what this one left. So does one that only its second run would settle. One that
// reads the network is left out, since its sources may have changed between the two.
//
// One that reads the network runs once a reconcile, so what it wrote may be behind
// a change made after it ran. The log names each such generator: another reconcile
// runs it on that change.
package reconcile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
)

// Options are what a reconcile runs.
type Options struct {
	// All runs every generator, as after a change to everything.
	All bool
	// Network also runs the generators whose output changes with no change to
	// the workspace, such as the pins, whose sources publish new versions.
	// Without it, a Network generator runs only when it declares OnChange
	// and a change affects it.
	Network bool
	// Reverse breaks every tie of the order the other way: where nothing
	// orders two generators, the later by name runs first. Generators whose
	// result depends on which of them ran first give another result.
	Reverse bool
	// Log, when set, is told of each run: the generator, what it did and how
	// long it took.
	Log io.Writer
}

// maxRuns is the most runs of one generator that change the workspace: a
// system whose generators keep writing something new, such as one each
// appends to what the other read, never repeats itself, but never settles.
const maxRuns = 20

// Generator is a generator as a reconcile needs it: what it declares, and the
// patterns of the files its code is built from.
type Generator struct {
	Files model.Files
	// Code is its own module's code, by which it runs after what writes it.
	Code []string
	// ClientCode is the code of the modules it uses as clients, directly or
	// through another. It waits for a pending generator that writes any, but
	// may be in a loop with one.
	ClientCode []string
}

// AffectedBy returns the patterns of the files a change to which affects g: those it
// reads, and those of its code and its clients'.
func (g *Generator) AffectedBy() []string {
	return slices.Concat(g.Files.Read(), g.Code, g.ClientCode)
}

// State is the workspace a reconcile changes, with changes of type C: an
// adapter implements it over a workspace that runs generators, and a test over
// files in memory.
type State[C any] interface {
	// Generators returns the generators of the workspace as it stands.
	Generators(ctx context.Context) (map[string]Generator, error)
	// Matching returns the files of the workspace that patterns match.
	Matching(ctx context.Context, patterns []string) ([]string, error)
	// Written returns the files among which f writes, whole or in part.
	Written(
		ctx context.Context, f model.Files, among func(string) bool,
	) ([]ownership.Write, error)
	// Run runs the generator name, which declares gens[name], and returns its
	// change, failing when the change is not one its declaration allows. When
	// the generator itself fails, the error is a GeneratorError.
	Run(ctx context.Context, name string, gens ownership.Declarations) (C, error)
	// Apply makes c the workspace's.
	Apply(c C)
	// Affects reports whether c changes a file patterns match; with no
	// patterns, whether it changes any.
	Affects(ctx context.Context, c C, patterns []string) (bool, error)
	// Changed returns the files c changes.
	Changed(ctx context.Context, c C) ([]string, error)
	// Declares reports whether c changes what declares the generators: the
	// modules' configuration, their entrypoints, or their code but what a
	// generator writes.
	Declares(ctx context.Context, c C) (bool, error)
	// Digest returns what tells the workspace's files apart from any others.
	Digest(ctx context.Context) (string, error)
}

// Configured is a State whose workspace has settings, which give a generator files that no
// declaration of its can name, since the workspace chooses them. A change to those affects
// the generator as one to what it reads does. They order nothing: a generator that writes
// one may run after the generator it is given to, which then runs again.
type Configured[C any] interface {
	State[C]

	// Given returns what reports whether c changes what the settings give the generator
	// name: a file they name, or the settings themselves.
	Given(ctx context.Context, c C) (func(name string) bool, error)
}

// GeneratorError is a generator's own failure, which a later run may not repeat.
type GeneratorError struct{ Err error }

func (f GeneratorError) Error() string { return f.Err.Error() }
func (f GeneratorError) Unwrap() error { return f.Err }

// Settle runs the generators start affects, or every one with opts.All, until
// none changes anything. What it runs next follows from the workspace and the
// generators left to run, so should both be as they were before, it would go
// round again for ever: the generators never settle. A generator that fails
// runs again when a change affects it; the reconcile fails, once nothing is left
// to run, for each whose last run failed, or else for each that changes what it
// wrote last when it runs again.
func Settle[C any](ctx context.Context, s State[C], start C, opts Options) error {
	r, err := begin(ctx, s, start, opts)
	if err != nil {
		return err
	}

	for {
		names := batch(r.pending, r.plan, r.gens, r.networked, opts)
		if len(names) == 0 {
			r.behind()

			if err := failing(r.failures, r.gens); err != nil {
				return err
			}

			return r.again(ctx)
		}

		for _, name := range names {
			delete(r.pending, name)

			if r.gens[name].Files.Network {
				r.networked[name] = true
			}
		}

		applied, err := r.take(ctx, runAll(ctx, s, names, ownershipOf(r.gens)))
		if err != nil {
			return err
		}

		if len(applied) == 0 {
			continue
		}

		if err := r.follow(ctx, applied); err != nil {
			return err
		}
	}
}

// reconciler is a reconcile under way: the workspace it changes, the
// generators and the plan they run by, those pending, and what it has run.
type reconciler[C any] struct {
	s    State[C]
	opts Options
	gens map[string]Generator
	plan plan
	// pending is the generators left to run, by name.
	pending map[string]bool
	// runs is, by generator, how many of its runs changed the workspace.
	runs map[string]int
	// wrote is the generators whose last run changed the workspace, but the Network ones.
	wrote map[string]bool
	// seen is, for repeats, each workspace and generators pending reached
	// before, by how many runs had changed the workspace then.
	seen map[string]int
	// ran is the runs that changed the workspace, in turn.
	ran []string
	// networked is the Network generators that have run, which run no more:
	// one runs at most once a reconcile, not counting a run that failed, so no
	// change of its own, or of what its change affects, runs it again, and a
	// network check and the upgrade it answers never affect each other round.
	networked map[string]bool
	// failures is, by generator, the error of a last run that failed.
	failures map[string]error
}

// begin returns a reconciler of the generators of s, with those start affects
// pending, or every one with opts.All, and with opts.Network every network
// generator too.
func begin[C any](ctx context.Context, s State[C], start C, opts Options) (*reconciler[C], error) {
	began := time.Now()

	gens, p, err := discoverGenerators(ctx, s, opts.Reverse, opts.Log)
	if err != nil {
		return nil, err
	}

	logStepf(opts.Log, began, "found %d generators, in this order: %s",
		len(gens), strings.Join(p.order, ", "))

	r := &reconciler[C]{
		s: s, opts: opts, gens: gens, plan: p, pending: map[string]bool{},
		runs: map[string]int{}, seen: map[string]int{}, failures: map[string]error{},
		networked: map[string]bool{}, wrote: map[string]bool{},
	}
	if opts.All {
		for name := range gens {
			r.pending[name] = true
		}
	} else {
		began = time.Now()

		if err := markAffected(ctx, s, start, gens, "", r.pending); err != nil {
			return nil, err
		}

		logStepf(opts.Log, began, "found what the change affects: %s",
			strings.Join(pendingNames(r.pending), ", "))
	}
	// A network generator's sources change, not the workspace, so with
	// opts.Network every one is pending, whatever the change affects.
	if opts.Network {
		for name, g := range gens {
			if g.Files.Network {
				r.pending[name] = true
			}
		}
	}

	return r, nil
}

// take takes results, a batch's runs, in turn: a generator's own failure is
// held until a change affects it again, a change to a file another of the batch
// changed before it leaves its generator pending, to run again on the result,
// and any other change is applied to the workspace. It returns the results it
// applied, and fails for a run that failed outside the generator itself, or
// for a generator that still changes the workspace after maxRuns runs that
// changed it.
func (r *reconciler[C]) take(ctx context.Context, results []result[C]) ([]result[C], error) {
	var (
		applied []result[C]
		touched []string
	)

	for _, res := range results {
		if f, ok := errors.AsType[GeneratorError](res.err); ok {
			r.failures[res.name] = f.Err
			// A failed run gave no result, so it does not count as its one.
			delete(r.networked, res.name)
			logRun(r.opts.Log, res.name, res.began,
				"failed, to run again when a change affects it: "+f.Err.Error())

			continue
		}

		if res.err != nil {
			logRun(r.opts.Log, res.name, res.began, "failed: "+res.err.Error())

			return nil, res.err
		}

		delete(r.failures, res.name)
		delete(r.wrote, res.name)

		changed, err := r.s.Changed(ctx, res.change)
		if err != nil {
			return nil, err
		}

		if len(changed) == 0 {
			logRun(r.opts.Log, res.name, res.began, "changed nothing")

			continue
		}

		if slices.ContainsFunc(changed, func(f string) bool { return slices.Contains(touched, f) }) {
			r.pending[res.name] = true
			// Its change is dropped, so its run does not count as its one.
			delete(r.networked, res.name)
			logRun(r.opts.Log, res.name, res.began,
				"changed a file another beside it changed, to run again on the result")

			continue
		}

		logRun(r.opts.Log, res.name, res.began, "changed the workspace")

		r.runs[res.name]++
		if r.runs[res.name] > maxRuns {
			return nil, fmt.Errorf("%s still changes the workspace after %d runs that changed it",
				res.name, maxRuns)
		}

		r.s.Apply(res.change)
		r.wrote[res.name] = !r.gens[res.name].Files.Network

		touched = append(touched, changed...)
		applied = append(applied, res)
	}

	return applied, nil
}

// follow finds the generators again when applied, the changes take applied,
// change what declares them, marks pending what each change affects, and fails
// when the workspace and the generators pending are as they were before.
func (r *reconciler[C]) follow(ctx context.Context, applied []result[C]) error {
	began := time.Now()

	var err error

	r.gens, r.plan, err = rediscover(ctx, r.s, applied, r.gens, r.plan, r.pending, r.opts.Reverse)
	if err != nil {
		return err
	}

	logStepf(r.opts.Log, began, "looked for new generators")

	for _, res := range applied {
		began = time.Now()

		if err := markAffected(ctx, r.s, res.change, r.gens, res.name, r.pending); err != nil {
			return err
		}

		logStepf(r.opts.Log, began, "found what %s's change affects: %s",
			res.name, strings.Join(pendingNames(r.pending), ", "))
		r.ran = append(r.ran, res.name)
	}

	began = time.Now()

	if err := repeats(ctx, r.s, r.pending, r.seen, r.ran); err != nil {
		return err
	}

	logStepf(r.opts.Log, began, "checked the workspace has not been here before")

	return nil
}

// again runs each generator whose last run changed the workspace once more, and fails for
// each that changes it again: nothing else did since, so it changes what it wrote itself. It
// applies none of it. A Network generator is left out, since its sources may have changed.
func (r *reconciler[C]) again(ctx context.Context) error {
	var names []string

	for _, name := range pendingNames(r.wrote) {
		if _, ok := r.gens[name]; ok {
			names = append(names, name)
		}
	}

	if len(names) == 0 {
		return nil
	}

	began := time.Now()

	var errs []error

	for _, res := range runAll(ctx, r.s, names, ownershipOf(r.gens)) {
		if res.err != nil {
			errs = append(errs, fmt.Errorf("%s, run again on what it wrote: %w", res.name, res.err))

			continue
		}

		changed, err := r.s.Changed(ctx, res.change)
		if err != nil {
			return err
		}

		if len(changed) > 0 {
			errs = append(errs, fmt.Errorf("%s changes its own output when it runs again: %s; write "+
				"it from its sources alone", res.name, strings.Join(changed, ", ")))
		}
	}

	logStepf(r.opts.Log, began, "ran each that changed the workspace again: %s",
		strings.Join(names, ", "))

	return errors.Join(errs...)
}

// behind tells the log of each Network generator that a change affects since the
// one run it has in a reconcile.
func (r *reconciler[C]) behind() {
	for _, name := range pendingNames(r.pending) {
		if r.networked[name] {
			Logf(r.opts.Log, "%s: ran before what it reads last changed, and reads the network "+
				"once a reconcile: reconcile again to run it on that\n", name)
		}
	}
}

// result is one run of a batch: the generator, when it began, and its change
// or its failure.
type result[C any] struct {
	name   string
	began  time.Time
	change C
	err    error
}

// runAll runs each of names at once, each against the workspace as it stands,
// and returns their results in the order of names.
func runAll[C any](
	ctx context.Context, s State[C], names []string, gens ownership.Declarations,
) []result[C] {
	out := make([]result[C], len(names))

	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			began := time.Now()
			c, err := s.Run(ctx, name, gens)
			out[i] = result[C]{name: name, began: began, change: c, err: err}
		})
	}

	wg.Wait()

	return out
}

// Precision is what a logged duration is rounded to.
const Precision = 100 * time.Millisecond

// logMu keeps the lines of generators that run at once whole, whatever log
// writes to.
var logMu sync.Mutex

// Logf writes format, with args, to log, when set. The log only reports on the
// reconcile, so a failure to write it does not fail the reconcile, and its
// error is dropped.
func Logf(log io.Writer, format string, args ...any) {
	if log == nil {
		return
	}

	logMu.Lock()
	defer logMu.Unlock()

	_, _ = fmt.Fprintf(log, format, args...)
}

// logRun tells log, when set, that the generator name, which began at began,
// did what.
func logRun(log io.Writer, name string, began time.Time, what string) {
	Logf(log, "%s: %s, in %s\n", name, what, time.Since(began).Round(Precision))
}

// logStepf tells log, when set, of a step of the reconcile's own, which began
// at began, as format and args say.
func logStepf(log io.Writer, began time.Time, format string, args ...any) {
	Logf(log, "  "+format+", in %s\n", append(args, time.Since(began).Round(Precision))...)
}

// pendingNames returns the generators pending, by name.
func pendingNames(pending map[string]bool) []string {
	var out []string

	for name, p := range pending {
		if p {
			out = append(out, name)
		}
	}

	slices.Sort(out)

	return out
}

// failing returns an error for each generator of gens whose last run, of
// those failures holds, failed.
func failing(failures map[string]error, gens map[string]Generator) error {
	var errs []error

	for _, name := range slices.Sorted(maps.Keys(failures)) {
		if _, ok := gens[name]; ok {
			errs = append(errs, fmt.Errorf("%s: %w", name, failures[name]))
		}
	}

	return errors.Join(errs...)
}

// repeats fails when the workspace of s and the generators pending are both
// as they were after an earlier run, which seen holds by how many had run, so
// the reconcile would go round again for ever. ran is the runs that changed
// the workspace, in turn; the error names those since the earlier one.
func repeats[C any](
	ctx context.Context, s State[C], pending map[string]bool, seen map[string]int, ran []string,
) error {
	digest, err := s.Digest(ctx)
	if err != nil {
		return err
	}

	var left []string

	for n, p := range pending {
		if p {
			left = append(left, n)
		}
	}

	slices.Sort(left)

	key := digest + "\x00" + strings.Join(left, "\x00")
	if at, ok := seen[key]; ok {
		return fmt.Errorf("the generators never settle: after %s, the workspace and the "+
			"generators left to run are as they were before", strings.Join(ran[at:], ", then "))
	}

	seen[key] = len(ran)

	return nil
}

// ownershipOf returns what each of gens declares.
func ownershipOf(gens map[string]Generator) ownership.Declarations {
	out := ownership.Declarations{}
	for name, g := range gens {
		out[name] = g.Files
	}

	return out
}

// batch returns the pending generators to run next, at once, in p's order,
// and none when none is left to run; a Network generator is left out once it
// has run, as networked says, and without opts.Network unless it declares
// OnChange. Of the pending generators, it takes those no other pending one
// writes for, outside a group of them that write for each other, so one that
// would run again once what feeds it ran waits for it: of each such group, the
// first in p's order, and no two of one module, which are built from the same
// code, so one's write into it would affect the other. None of them writes for
// another, so each reads the same workspace whether the others run before it
// or beside it.
func batch(
	pending map[string]bool, p plan, gens map[string]Generator,
	networked map[string]bool, opts Options,
) []string {
	var runnable []string

	for _, name := range p.order {
		if pending[name] && runs(gens[name].Files, networked[name], opts) {
			runnable = append(runnable, name)
		}
	}

	feeds := p.feeds.within(runnable)
	group := groupIndex(components(runnable, feeds))
	fed := map[int]bool{}

	for a, bs := range feeds {
		for b := range bs {
			if group[a] != group[b] {
				fed[group[b]] = true
			}
		}
	}

	var out []string

	taken, modules := map[int]bool{}, map[string]bool{}

	for _, name := range runnable {
		module, _, _ := strings.Cut(name, "/")
		if g := group[name]; !fed[g] && !taken[g] && !modules[module] {
			taken[g], modules[module] = true, true

			out = append(out, name)
		}
	}

	return out
}

// runs reports whether a pending generator that declares f may run: any but a
// Network generator, and that only until a run of it succeeds, as ran says, and
// only with opts.Network unless its declaration says a change affects it.
func runs(f model.Files, ran bool, opts Options) bool {
	if !f.Network {
		return true
	}

	return !ran && (opts.Network || f.OnChange)
}

// Affected returns the generators of gens that c affects, sorted, as a reconcile
// affects them: those c affects through what AffectedBy returns, or through what the
// settings of a Configured workspace give them.
func Affected[C any](
	ctx context.Context, s State[C], c C, gens map[string]Generator,
) ([]string, error) {
	pending := map[string]bool{}
	if err := markAffected(ctx, s, c, gens, "", pending); err != nil {
		return nil, err
	}

	return pendingNames(pending), nil
}

// markAffected marks pending each generator but by that c affects, as Affected says. It
// asks of every generator at once.
func markAffected[C any](
	ctx context.Context, s State[C], c C,
	gens map[string]Generator, by string, pending map[string]bool,
) error {
	var names []string

	for _, name := range slices.Sorted(maps.Keys(gens)) {
		if name != by && !pending[name] {
			names = append(names, name)
		}
	}

	given := func(string) bool { return false }

	if configured, ok := s.(Configured[C]); ok {
		var err error
		if given, err = configured.Given(ctx, c); err != nil {
			return err
		}
	}

	affected := make([]bool, len(names))
	errs := make([]error, len(names))

	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			g := gens[name]
			affected[i], errs[i] = s.Affects(ctx, c, g.AffectedBy())
		})
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		return err
	}

	for i, name := range names {
		pending[name] = affected[i] || given(name)
	}

	return nil
}

// rediscover returns the generators and their order again when one of
// applied changes what declares them, marking each new one pending.
func rediscover[C any](
	ctx context.Context, s State[C], applied []result[C],
	gens map[string]Generator, p plan, pending map[string]bool, reverse bool,
) (map[string]Generator, plan, error) {
	declares := false

	for _, r := range applied {
		d, err := s.Declares(ctx, r.change)
		if err != nil {
			return nil, plan{}, err
		}

		if declares = d; declares {
			break
		}
	}

	if !declares {
		return gens, p, nil
	}

	found, foundPlan, err := discoverGenerators(ctx, s, reverse, nil)
	if err != nil {
		return nil, plan{}, err
	}

	for name := range found {
		if _, ok := gens[name]; !ok {
			pending[name] = true
		}
	}

	for name := range pending {
		if _, ok := found[name]; !ok {
			delete(pending, name)
		}
	}

	return found, foundPlan, nil
}

// plan is how a reconcile picks what runs next: the order generators run in,
// and, for each, those it writes for, which read it or are built from it,
// themselves or through a client.
type plan struct {
	order []string
	feeds edges
}

// discoverGenerators returns the generators of s, and the plan they run by, its ties
// broken the other way with reverse. It tells log, when set, of each group of
// generators that run together, and why.
func discoverGenerators[C any](
	ctx context.Context, s State[C], reverse bool, log io.Writer,
) (map[string]Generator, plan, error) {
	gens, err := s.Generators(ctx)
	if err != nil {
		return nil, plan{}, err
	}

	code, data, clients, err := derive(ctx, s, gens)
	if err != nil {
		return nil, plan{}, err
	}

	names := slices.Sorted(maps.Keys(gens))

	order, err := ordered(names, code, data, reverse)
	if err != nil {
		return nil, plan{}, err
	}

	feeds := code.union(data).union(clients)
	logGroups(log, names, feeds)

	return gens, plan{order, feeds}, nil
}

// logGroups tells log, when set, of each group of names that reach each other
// through after: its members, then each edge between them.
func logGroups(log io.Writer, names []string, after edges) {
	if log == nil {
		return
	}

	for _, g := range components(names, after.within(names)) {
		if len(g) < 2 {
			continue
		}

		Logf(log, "  these run together until they settle: %s\n", strings.Join(g, ", "))

		for _, a := range g {
			for _, b := range slices.Sorted(maps.Keys(after[a])) {
				if slices.Contains(g, b) {
					Logf(log, "    %s writes %s, which %s reads or is built from\n",
						a, after[a][b].File, b)
				}
			}
		}
	}
}

// edge is why a generator runs before another: a file the other reads, or of
// its code, that it writes, whole or in part.
type edge = ownership.Write

// edges are, for each generator, those that run after it, each by its edge.
type edges map[string]map[string]edge

// add records that a runs before b by w, an edge through a whole write
// standing for any other.
func (e edges) add(a, b string, w edge) {
	if e[a] == nil {
		e[a] = map[string]edge{}
	}

	if old, ok := e[a][b]; !ok || (w.Whole && !old.Whole) {
		e[a][b] = w
	}
}

// within returns the edges of e between names.
func (e edges) within(names []string) edges {
	out := edges{}

	for _, a := range names {
		for b, w := range e[a] {
			if slices.Contains(names, b) {
				out.add(a, b, w)
			}
		}
	}

	return out
}

// whole returns the edges of e through a whole write.
func (e edges) whole() edges {
	out := edges{}

	for a, bs := range e {
		for b, w := range bs {
			if w.Whole {
				out.add(a, b, w)
			}
		}
	}

	return out
}

// union returns the edges of e and f, an edge through a whole write standing
// for any other.
func (e edges) union(f edges) edges {
	out := edges{}

	for _, g := range []edges{e, f} {
		for a, bs := range g {
			for b, w := range bs {
				out.add(a, b, w)
			}
		}
	}

	return out
}

// derive returns, for each generator, those that run after it: by code, each
// built from a file it writes; by data, each that declares it reads a file it
// writes; by clients, each whose clients are built from one. A generator's
// output depends on all three, so it waits for what writes them. An edge is
// whole when the generator writes any such file whole. Generators of one module
// are built from the same code, so a write into it orders none of them by code,
// as a generator's write into what it reads or is built from orders nothing; it
// affects the others all the same. A claim that yields, such as a formatter's,
// orders nothing either: whatever runs after it, its part is the one that gives
// way.
func derive[C any](
	ctx context.Context, s State[C], gens map[string]Generator,
) (code, data, clients edges, err error) {
	names := slices.Sorted(maps.Keys(gens))

	codeFiles, codeKey, err := filesOf(ctx, s, gens, func(g Generator) []string { return g.Code })
	if err != nil {
		return nil, nil, nil, err
	}

	readFiles, _, err := filesOf(ctx, s, gens, func(g Generator) []string { return g.Files.Inputs })
	if err != nil {
		return nil, nil, nil, err
	}

	clientFiles, _, err := filesOf(ctx, s, gens, func(g Generator) []string { return g.ClientCode })
	if err != nil {
		return nil, nil, nil, err
	}

	code, data, clients = edges{}, edges{}, edges{}

	for _, a := range names {
		written, err := s.Written(ctx, gens[a].Files, func(f string) bool {
			return slices.ContainsFunc(names, func(b string) bool {
				return codeFiles[b][f] || readFiles[b][f] || clientFiles[b][f]
			})
		})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w", a, err)
		}

		for _, w := range written {
			for _, b := range names {
				if a == b {
					continue
				}

				if codeKey[a] != codeKey[b] && codeFiles[b][w.File] {
					code.add(a, b, w)
				}

				if readFiles[b][w.File] {
					data.add(a, b, w)
				}

				if clientFiles[b][w.File] {
					clients.add(a, b, w)
				}
			}
		}
	}

	return code, data, clients, nil
}

// filesOf returns, for each generator of gens, the files the patterns of
// returns match, and a key the same for generators with the same patterns.
func filesOf[C any](
	ctx context.Context, s State[C], gens map[string]Generator, patterns func(Generator) []string,
) (files map[string]map[string]bool, keys map[string]string, err error) {
	files = map[string]map[string]bool{}
	keys = map[string]string{}
	byKey := map[string]map[string]bool{}

	for name, g := range gens {
		p := patterns(g)

		key := strings.Join(p, "\x00")
		if _, ok := byKey[key]; !ok {
			byKey[key] = map[string]bool{}

			if len(p) > 0 {
				var matched []string
				if matched, err = s.Matching(ctx, p); err != nil {
					return nil, nil, err
				}

				for _, f := range matched {
					byKey[key][f] = true
				}
			}
		}

		files[name], keys[name] = byKey[key], key
	}

	return files, keys, nil
}

// ordered returns names in an order in which each comes before those it has
// an edge to, by code or data, but within a group of generators that reach
// each other, which run in the order their code edges alone give, and again
// as each affects the others, until they settle. Groups run in turn, each when
// none it depends on is left. It is an error when every edge of a loop of code
// edges is a file written whole: two generators each built from what the other
// writes whole settle in no order, since neither has code before the other runs.
// In a loop with an edge through a part of a file, as a requirement a floor raises
// in a go.mod, that file is there, so its generators run until they settle, as
// those of a loop of data edges do, which only read what each other write.
//
// With reverse, ties go the other way: a group's members, and groups nothing
// orders, run by name from the last.
func ordered(names []string, code, data edges, reverse bool) ([]string, error) {
	cmp := strings.Compare
	if reverse {
		cmp = func(a, b string) int { return strings.Compare(b, a) }
	}

	whole := code.whole()
	for _, g := range components(names, whole) {
		if err := wholeLoop(g, whole); err != nil {
			return nil, err
		}
	}

	return layered(names, code.union(data), []edges{code}, data, cmp), nil
}

// layered returns names with each group of those that reach each other by
// layer after what it depends on, and the members of each group in the order
// the layers of rest give, in turn. Of the groups free to run next, the one
// that the fewest of those yet to run feed by prefer goes first, so what reads
// the others' output waits for most of it; cmp breaks what ties remain.
func layered(
	names []string, layer edges, rest []edges, prefer edges, cmp func(a, b string) int,
) []string {
	after := layer.within(names)

	groups := components(names, after)
	for i, g := range groups {
		slices.SortFunc(g, cmp)

		if len(g) > 1 && len(rest) > 0 {
			groups[i] = layered(g, rest[0], rest[1:], prefer, cmp)
		}
	}

	before, follows := dependencies(groups, after)
	first := func(g []string) string { return slices.MinFunc(g, cmp) }
	done := map[string]bool{}

	var ready []int

	for i := range groups {
		if before[i] == 0 {
			ready = append(ready, i)
		}
	}

	var order []string

	for len(ready) > 0 {
		slices.SortFunc(ready, func(a, b int) int {
			if d := waiting(names, done, prefer, groups[a]) -
				waiting(names, done, prefer, groups[b]); d != 0 {
				return d
			}

			return cmp(first(groups[a]), first(groups[b]))
		})
		g := ready[0]
		ready = ready[1:]

		order = append(order, groups[g]...)
		for _, n := range groups[g] {
			done[n] = true
		}

		for h := range follows[g] {
			before[h]--
			if before[h] == 0 {
				ready = append(ready, h)
			}
		}
	}

	return order
}

// groupIndex returns, for each name of groups, the index of its group.
func groupIndex(groups [][]string) map[string]int {
	out := map[string]int{}

	for i, g := range groups {
		for _, n := range g {
			out[n] = i
		}
	}

	return out
}

// dependencies returns, for each of groups, by its index, how many other
// groups it runs after by after, and the groups that run after it.
func dependencies(groups [][]string, after edges) (before []int, follows []map[int]bool) {
	group := groupIndex(groups)
	before = make([]int, len(groups))
	follows = make([]map[int]bool, len(groups))

	for a, bs := range after {
		for b := range bs {
			ga, gb := group[a], group[b]
			if ga == gb {
				continue
			}

			if follows[ga] == nil {
				follows[ga] = map[int]bool{}
			}

			if !follows[ga][gb] {
				follows[ga][gb] = true
				before[gb]++
			}
		}
	}

	return before, follows
}

// waiting returns how many edges of prefer reach g from the names outside it
// that are not done: how much of what is yet to run feeds g.
func waiting(names []string, done map[string]bool, prefer edges, g []string) int {
	n := 0

	for _, a := range names {
		if done[a] || slices.Contains(g, a) {
			continue
		}

		for b := range prefer[a] {
			if slices.Contains(g, b) {
				n++
			}
		}
	}

	return n
}

// components returns the groups of names that reach each other through after,
// each sorted, by Tarjan's algorithm.
func components(names []string, after edges) [][]string {
	index, low := map[string]int{}, map[string]int{}
	onStack := map[string]bool{}

	var (
		stack  []string
		groups [][]string
		visit  func(n string)
	)

	visit = func(n string) {
		index[n], low[n] = len(index), len(index)
		stack = append(stack, n)

		onStack[n] = true
		for _, b := range slices.Sorted(maps.Keys(after[n])) {
			if _, seen := index[b]; !seen {
				visit(b)
				low[n] = min(low[n], low[b])
			} else if onStack[b] {
				low[n] = min(low[n], index[b])
			}
		}

		if low[n] != index[n] {
			return
		}

		var g []string

		for {
			m := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[m] = false

			g = append(g, m)
			if m == n {
				break
			}
		}

		slices.Sort(g)
		groups = append(groups, g)
	}
	for _, n := range names {
		if _, seen := index[n]; !seen {
			visit(n)
		}
	}

	return groups
}

// wholeLoop returns an error naming a loop of the group g, each built from what the one
// before it writes whole, given their edges through a whole write, if g has two or more.
func wholeLoop(g []string, whole edges) error {
	if len(g) < 2 {
		return nil
	}

	a := g[0]
	b := slices.Sorted(maps.Keys(whole.within(g)[a]))[0]
	loop := append([]string{a}, route(b, a, g, whole)...)

	steps := make([]string, 0, len(loop)-1)
	for i, n := range loop[:len(loop)-1] {
		steps = append(steps, fmt.Sprintf("%s writes whole %s, of %s",
			n, whole[n][loop[i+1]].File, loop[i+1]))
	}

	return errors.New("these generators are each built from what another writes " +
		"whole, so they settle in no order: " + strings.Join(steps, "; "))
}

// route returns the shortest way from node one to node to within g through
// after, both ends included.
func route(from, to string, g []string, after edges) []string {
	prev := map[string]string{from: ""}

	queue := []string{from}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]

		if n == to {
			break
		}

		for _, b := range slices.Sorted(maps.Keys(after[n])) {
			if _, seen := prev[b]; !seen && slices.Contains(g, b) {
				prev[b] = n
				queue = append(queue, b)
			}
		}
	}

	var out []string
	for n := to; n != ""; n = prev[n] {
		out = append(out, n)
	}

	slices.Reverse(out)

	return out
}
