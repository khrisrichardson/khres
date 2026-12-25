// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package host runs checks and generators on a Git checkout on the host, with no
// Dagger: the fast way to hear what a check would say, before Dagger, whose verdict
// counts, says it, and to see or make what a generator would change.
//
// It rests on checks, and the engine's checkout and discovery.
package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Advice is how a check ended on the host. It is no receipt, and holds none, since
// the host is not held to what a verdict rests on: nothing that records a verdict
// takes one.
type Advice struct {
	// Check is the check's name.
	Check string
	// Item is the item of a collection it judged, and "" for a check of none.
	Item string
	// Outcome is how it ended.
	Outcome outcome.Outcome
	// Reason is why it could not run, and "" when it ran.
	Reason string
	// Examined names what it judged.
	Examined []string
	// Found is each thing it found.
	Found []checks.Finding
	// NetworkOpen is whether a tool it ran could reach the network though the check
	// forbade it.
	NetworkOpen bool
}

// String returns a in lines: the check and how it ended, and each thing it found.
func (a *Advice) String() string {
	var b strings.Builder

	b.WriteString(a.Check)

	if a.Item != "" {
		b.WriteString(" of " + a.Item)
	}

	b.WriteString(": " + a.Outcome.String())

	if a.Reason != "" {
		b.WriteString(": " + a.Reason)
	}

	if a.NetworkOpen {
		b.WriteString(" (a tool it ran could reach the network, which it forbade)")
	}

	for _, f := range a.Found {
		fmt.Fprintf(&b, "\n  %s: %s: %s", f.URI, f.Rule, f.Message)
	}

	return b.String()
}

// Run judges the working tree of the checkout whose root is dir by each of all, and
// returns how each ended, in order: once for each item, by its key, of a check that
// judges the items of a collection. A check sees only the files its Files name, as
// under Dagger. runner runs the tools they ask for; when it is nil, a check that
// asks for one could not run.
//
// A check that needs Dagger could not run, and says what it needs. So could, for
// now, one that reads the workspace's history or its Dagger modules. One of a
// collection with no item could not run either.
//
// Its error is why it could not read the checkout.
func Run(
	ctx context.Context, dir string, runner command.Runner, all ...*checks.Check,
) ([]Advice, error) {
	files, err := workingTree(dir)
	if err != nil {
		return nil, err
	}

	advice := make([]Advice, 0, len(all))
	for _, c := range all {
		advice = append(advice, judge(ctx, files, runner, c)...)
	}

	return advice, nil
}

// workingTree returns the working tree of the checkout whose root is dir.
func workingTree(dir string) (fs.FS, error) {
	from, err := checkout.Open(dir)
	if err != nil {
		return nil, err
	}

	files, err := from.WorkingTree()
	if err != nil {
		return nil, fmt.Errorf("read the checkout at %s: %w", dir, err)
	}

	return files, nil
}

// judge returns how c ends on files: on each item, for a check of a collection's.
func judge(
	ctx context.Context, files fs.FS, runner command.Runner, c *checks.Check,
) []Advice {
	places, err := placesOf(ctx, files, c)
	if err != nil {
		return []Advice{ended(c, "", nil, err)}
	}

	advice := make([]Advice, 0, len(places))

	for _, p := range places {
		watched := &watch{runner: runner}
		p.Runner = watched

		judgment, err := c.JudgeIn(ctx, p)
		a := ended(c, p.Item, judgment, err)
		a.NetworkOpen = watched.open.Load()

		advice = append(advice, a)
	}

	return advice
}

// ended returns how c ended on item: with judgment, or because of err.
func ended(c *checks.Check, item string, judgment *checks.Judgment, err error) Advice {
	// The rules of a receipt decide the outcome here too. It takes a version, which
	// the host has none of, so this receipt goes no further.
	run := outcome.NewRun(c.Name, "host")
	if err != nil {
		outcome.Failed(run, err)
	} else {
		judgment.Record(run)
	}

	advice := Advice{Check: c.Name, Item: item, Outcome: outcome.Of(run)}

	switch {
	case err != nil:
		advice.Reason = err.Error()
	case advice.Outcome == outcome.CouldNotRun:
		advice.Reason = "it examined nothing"
	default:
		advice.Examined, advice.Found = judgment.Examined, judgment.Found
	}

	return advice
}

// placesOf returns where c judges files: one place, or one for each item of the
// collection it names, by its key. It fails when c can't run on the host, or has
// nothing to judge.
func placesOf(ctx context.Context, files fs.FS, c *checks.Check) ([]checks.Place, error) {
	if err := c.Valid(); err != nil {
		return nil, err
	}

	if needs := lacks(c.Needs, c.Files); needs != "" {
		return nil, needsDagger(needs)
	}

	if c.Files.Collection != "" {
		return itemsOf(ctx, files, c.Files)
	}

	declared, err := cut(ctx, files, c.Files)
	if err != nil {
		return nil, err
	}

	return []checks.Place{{Tree: tree.FS{FS: declared}}}, nil
}

// itemsOf returns the place of each item of the collection f names, by its key, as
// the engine's collection reads each. It refuses a collection with none.
func itemsOf(ctx context.Context, files fs.FS, f model.Files) ([]checks.Place, error) {
	d, err := discovery.Collection(f.Collection)
	if err != nil {
		return nil, err
	}

	root, err := cut(ctx, files, d.Root(f))
	if err != nil {
		return nil, err
	}

	items, err := d.Items(ctx, tree.FS{FS: root})
	if err != nil {
		return nil, fmt.Errorf("find the items of %s: %w", f.Collection, err)
	}

	if len(items) == 0 {
		return nil, &discovery.ExaminedNothingError{StandIns: []string{f.Collection}}
	}

	places := make([]checks.Place, 0, len(items))

	for _, key := range slices.Sorted(maps.Keys(items)) {
		reads, err := discovery.ItemReads(ctx, tree.FS{FS: root}, f, items[key])
		if err != nil {
			return nil, err
		}

		own := fstest.MapFS{}
		if err := add(ctx, own, root, reads); err != nil {
			return nil, err
		}

		places = append(places, checks.Place{Item: key, Tree: tree.FS{FS: own}})
	}

	return places, nil
}

// lacks returns what a check or a generator of files needs that this package does not
// give it, needs when it says so itself, or "".
func lacks(needs string, files model.Files) string {
	switch {
	case needs != "":
		return needs
	case files.DaggerModules:
		return "the workspace's Dagger modules"
	case files.History:
		return "the Git history"
	default:
		return ""
	}
}

// cut returns the files of from that f reads, once each Discovery it reads has found
// its own, as the engine reads f: of a file a Discovery holds part of, only that
// part, unless f reads it whole through another pattern.
func cut(ctx context.Context, from fs.FS, f model.Files) (fs.FS, error) {
	whole, held, err := discovery.Resolve(ctx, f, func(model.Files) tree.Tree {
		return tree.FS{FS: from}
	})
	if err != nil {
		return nil, err
	}

	out := fstest.MapFS{}

	for name, contents := range held {
		out[name] = &fstest.MapFile{Data: []byte(contents), Mode: readable}
	}

	return out, add(ctx, out, from, whole.Read())
}

// add adds to out the files of from that patterns match, which none does when there
// are no patterns.
func add(ctx context.Context, out fstest.MapFS, from fs.FS, patterns []string) error {
	// To a tree, no pattern at all matches every file.
	if len(patterns) == 0 {
		return nil
	}

	names, err := tree.FS{FS: from}.Matching(ctx, patterns)
	if err != nil {
		return fmt.Errorf("find the files it reads: %w", err)
	}

	for _, name := range names {
		file, err := fileOf(from, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}

		out[name] = file
	}

	return nil
}

// readable is the mode of a file of which a check holds a part.
const readable fs.FileMode = 0o644

// fileOf returns the file at name in from, or the symbolic link itself.
func fileOf(from fs.FS, name string) (*fstest.MapFile, error) {
	info, err := fs.Lstat(from, name)
	if err != nil {
		return nil, err
	}

	file := &fstest.MapFile{Mode: info.Mode()}

	if info.Mode().Type() == fs.ModeSymlink {
		target, linkErr := fs.ReadLink(from, name)
		file.Data = []byte(target)

		return file, linkErr
	}

	file.Data, err = fs.ReadFile(from, name)

	return file, err
}

// watch runs what its runner does, and notes whether a tool had a network the check
// forbade it.
type watch struct {
	runner command.Runner
	open   atomic.Bool
}

// Run implements command.Runner. It fails when there is no runner.
func (w *watch) Run(ctx context.Context, request *command.Request) (*command.Result, error) {
	if w.runner == nil {
		return nil, command.Failed(errors.New("nothing here runs tools"), "")
	}

	result, err := w.runner.Run(ctx, request)
	if err == nil && result.NetworkOpen {
		w.open.Store(true)
	}

	return result, err
}
