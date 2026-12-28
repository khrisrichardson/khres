// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package moves looks up the pins of a workspace with the pin transformers, and says of
// each that it moves, that it is current, or why it is held or could not be looked up.
// The transformers write no pin: those that move are moved as the lookup's report says.
//
// It reads trees through the engine's ports, and reaches the transformers, the signature
// rules and the sources of pins through Host, so nothing here depends on what runs them.
package moves

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"

	"dagger/transform/claims"
	"dagger/transform/marked"
)

// Host runs what moves pins, over trees of type T.
type Host[T tree.Tree] interface {
	// Transformers returns the KRM functions of source, each held to the update
	// policy of workspace, which source is or adds files to.
	Transformers(ctx context.Context, source, workspace T) ([]Transformer[T], error)
	// Rejected returns those of moved, setters of pinned, whose value its signature
	// rule rejects.
	Rejected(ctx context.Context, pinned T, moved []string) ([]Rejection, error)
	// Edited returns from with edits made to it.
	Edited(ctx context.Context, from T, edits tree.Edits) (T, error)
	// Applied returns what moving the pins of source as report, Renovate's report.json,
	// offers does, each looked up again at its source.
	Applied(ctx context.Context, source T, report string) (*pinsapply.Result, error)
}

// Transformer is a KRM function that may move pins, those it claims.
type Transformer[T tree.Tree] interface {
	claims.Function
	// Attempt runs it over source. Its error is why it could not be run; one that ran
	// and failed says so in the Attempt.
	Attempt(ctx context.Context, source T) (*Attempt[T], error)
}

// Attempt is what a transformer did.
type Attempt[T tree.Tree] struct {
	// Tree is the source with the pins it moved. It means nothing when Failure is not
	// empty.
	Tree T
	// Failure is why it failed, or empty.
	Failure string
	// Results are what it reported of its pins, whether or not it failed.
	Results []Result
}

// Result is what is kept of a result a pin transformer reported about the pins of one
// source.
type Result struct {
	Source, Reason, Detail string

	// Setter is the name the setters of those pins give, and File the file whose
	// pins moved, which a result about every pin of the source leaves empty.
	Setter, File string
	// Version is the version the pins moved to or are at, Young the newest the
	// release-age floor passed over, and Published when that was published.
	Version, Young, Published string
	// Failed is true when the transformer that reported it failed, so what it says
	// moved did not.
	Failed bool
}

// LookedUp is what a lookup of a workspace's marked pins found.
type LookedUp struct {
	// Found is what was found of each pin.
	Found []pinsreport.Found
	// Problems are what went wrong that is about no one pin.
	Problems []string

	// pins are the pins Found is about, in its order, and records why each source's
	// moved or held.
	pins    []marked.Pin
	records []Record
}

// Unread returns why each pin that was not looked up was not, with the Problems, or
// nothing when every one was.
func (l *LookedUp) Unread() []string {
	return slices.Concat(l.Problems, pinsreport.Unread(l.Found))
}

// Lookup looks up the marked pins of source, and moves none.
func Lookup[T tree.Tree](ctx context.Context, host Host[T], source T) (*LookedUp, error) {
	before, err := marked.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	// Only the transformers and the signature rules read the stand-ins: what the report
	// and the update policy name is the pin where it stands.
	standIns, err := marked.StandInsOf(ctx, source, before)
	if err != nil {
		return nil, err
	}

	var added, removed tree.Edits
	for _, name := range slices.Sorted(maps.Keys(standIns.Files)) {
		added = append(added, tree.Write(name, standIns.Files[name]))
		removed = append(removed, tree.Remove(name))
	}

	with, err := edited(ctx, host, source, added)
	if err != nil {
		return nil, err
	}

	r, err := runAll(ctx, host, with, source)
	if err != nil {
		return nil, err
	}

	for i := range r.results {
		of := &r.results[i]
		of.File, of.Detail = standIns.SourceOf(of.File), standIns.Said(of.Detail)
	}

	var problems []string

	for _, failed := range r.failed {
		problems = append(problems, standIns.Said(declaration.Explain(failed).Error()))
	}

	// Which moves a signature rule rejects is asked of every move at once, so when
	// it cannot be told, none is known to be allowed.
	h, unchecked := hold(ctx, host, with, r.pinned)
	if unchecked != nil {
		h, unchecked = &holds[T]{}, declaration.Explain(unchecked)
		problems = append(problems, unchecked.Error())
	}

	without, err := edited(ctx, host, r.pinned, removed)
	if err != nil {
		return nil, err
	}

	after, err := marked.Read(ctx, without)
	if err != nil {
		return nil, err
	}

	err = standIns.Move(ctx, r.pinned, after)
	if err != nil {
		return nil, err
	}

	found, err := foundPins(before, after, r.results, h.held, unchecked)
	if err != nil {
		return nil, err
	}

	return &LookedUp{
		Found: found, Problems: problems,
		pins: before, records: recordsOf(r.results, h.held, h.was, h.now),
	}, nil
}

// edited returns from with edits made to it by host, or from when there are none.
func edited[T tree.Tree](
	ctx context.Context, host Host[T], from T, edits tree.Edits,
) (T, error) {
	if len(edits) == 0 {
		return from, nil
	}

	return host.Edited(ctx, from, edits)
}

// ran is what the pin transformers did with a tree.
type ran[T tree.Tree] struct {
	// pinned is the tree with the pins moved, but those of a transformer that failed.
	pinned T
	// results are what each transformer reported of its pins.
	results []Result
	// failed is why each transformer that failed did.
	failed []error
}

// runAll runs every pin transformer host has over source, each on what the last wrote,
// held to the update policy of workspace, which source is or adds stand-ins to. One that
// fails changes nothing, and the rest still run.
func runAll[T tree.Tree](
	ctx context.Context, host Host[T], source, workspace T,
) (*ran[T], error) {
	functions, err := host.Transformers(ctx, source, workspace)
	if err != nil {
		return nil, err
	}

	pins, err := khrespins.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	transformers, err := claims.Set(ctx, functions, claims.Claimable(pins))
	if err != nil {
		return nil, err
	}

	r := &ran[T]{pinned: source}

	for _, t := range transformers {
		name, err := t.Name(ctx)
		if err != nil {
			return nil, err
		}

		if err := r.run(ctx, name, t); err != nil {
			r.failed = append(r.failed, err)
		}
	}

	return r, nil
}

// run runs t, the transformer named name, on what those before it wrote, and keeps
// what it reported and, when it did not fail, what it wrote.
func (r *ran[T]) run(ctx context.Context, name string, t Transformer[T]) error {
	attempt, err := t.Attempt(ctx, r.pinned)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	if attempt.Failure != "" {
		for i := range attempt.Results {
			attempt.Results[i].Failed = true
		}

		r.results = append(r.results, attempt.Results...)

		return errors.New(failed(attempt.Failure, attempt.Results))
	}

	r.pinned, r.results = attempt.Tree, append(r.results, attempt.Results...)

	return nil
}

// failed returns failure, which names the transformer that failed and why, with
// what each source its results could not read said, where failure only counts
// them.
func failed(failure string, results []Result) string {
	says := []string{failure}

	for i := range results {
		if r := &results[i]; r.Reason == reasonUnreadable && !strings.Contains(failure, r.Detail) {
			says = append(says, r.Detail)
		}
	}

	return strings.Join(says, "\n")
}
