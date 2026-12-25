// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// Change is what a generator would do to a checkout. It is no verdict: only Dagger
// says that a generated file is stale.
type Change struct {
	// Generator is the generator's name.
	Generator string
	// Files are the files it changes, in order, and none when each is as it writes it.
	Files []string
	// Diff is the change itself, which a checkout's Apply makes.
	Diff tree.Diff
	// Reason is why the generator could not run, and "" when it ran.
	Reason string
	// NetworkOpen is whether a tool ran with the network the generator forbade it.
	NetworkOpen bool
}

// String returns c as lines for a person: the generator, and each file it changes.
func (c *Change) String() string {
	var b strings.Builder

	b.WriteString(c.Generator)

	switch {
	case c.Reason != "":
		b.WriteString(": could not run: " + c.Reason)
	case len(c.Files) == 0:
		b.WriteString(": no change")
	default:
		b.WriteString(": changes")
	}

	if c.NetworkOpen {
		b.WriteString(" (a tool that should have had no network had one)")
	}

	for _, name := range c.Files {
		b.WriteString("\n  " + name)
	}

	return b.String()
}

// Generate runs each of all on the checkout whose root is dir, with runner running
// their tools, and returns what each would change, in order. It writes nothing, so
// each generator reads the checkout as it is, not as another would leave it. To make
// a change, apply its Diff to the checkout.
//
// A generator sees the files its Files name, as a check does, and one that changes
// what its Files do not say it writes could not run. Nor could one that needs
// Dagger, which says what it needs, or one that writes in its own module, whose
// directory Dagger alone knows.
func Generate(
	ctx context.Context, dir string, runner command.Runner, all ...*checks.Generator,
) ([]Change, error) {
	files, err := workingTree(dir)
	if err != nil {
		return nil, err
	}

	changes := make([]Change, 0, len(all))

	for _, g := range all {
		watched := &watch{runner: runner}
		change := Change{Generator: g.Name}

		diff, changed, err := changeOf(ctx, files, watched, g)
		if err != nil {
			change.Reason = err.Error()
		} else {
			change.Diff, change.Files = diff, changed
		}

		change.NetworkOpen = watched.open.Load()
		changes = append(changes, change)
	}

	return changes, nil
}

// changeOf returns the change g makes to files, and the files it changes.
func changeOf(
	ctx context.Context, files fs.FS, runner command.Runner, g *checks.Generator,
) (tree.Diff, []string, error) {
	if needs := lacks(g.Needs, g.Files); needs != "" {
		return tree.Diff{}, nil, needsDagger(needs)
	}

	if slices.ContainsFunc(g.Files.Outputs, func(o model.Output) bool { return o.InModule }) {
		return tree.Diff{}, nil, needsDagger("the directory of its own module")
	}

	declared, err := cut(ctx, files, g.Files)
	if err != nil {
		return tree.Diff{}, nil, err
	}

	edits, err := g.EditsIn(ctx, checks.Place{Tree: tree.FS{FS: declared}, Runner: runner})
	if err != nil {
		return tree.Diff{}, nil, err
	}

	diff, err := edits.Diff(files)
	if err != nil {
		return tree.Diff{}, nil, err
	}

	// The generator holds itself to its declaration under Dagger, by the same rule.
	err = ownership.Declarations{g.Name: g.Files}.CheckOwn(ctx, g.Name, diff)
	if err != nil {
		return tree.Diff{}, nil, err
	}

	changed, err := diff.Changed(ctx, nil, nil)
	if err != nil {
		return tree.Diff{}, nil, fmt.Errorf("find what it changes: %w", err)
	}

	return diff, slices.DeleteFunc(changed, func(name string) bool {
		return strings.HasSuffix(name, "/")
	}), nil
}

// needsDagger returns why a check or a generator with needs could not run here.
func needsDagger(needs string) error {
	return errors.New("it needs " + needs + ": run it with Dagger")
}
