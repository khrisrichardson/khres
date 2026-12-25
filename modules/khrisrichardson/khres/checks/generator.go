// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package checks

import (
	"context"
	"errors"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Generator is a generator of a workspace's files, as Check is a check of them: the
// Dagger function that is the generator and what runs it anywhere else edit by the
// same code. It has Edits or a Needs, and never both.
type Generator struct {
	// Name is the name Dagger gives it, such as "generate/pins".
	Name string
	// Files are what it reads of the workspace, and what it writes.
	Files model.Files
	// Edits returns what it does to what place holds. Its error is why the generator
	// could not run.
	Edits func(ctx context.Context, place Place) (tree.Edits, error)
	// Needs says what the generator needs that only Dagger gives it, as the end of
	// "it needs".
	Needs string
}

// Valid fails unless g says how it edits, or what it needs to, and what it writes.
func (g *Generator) Valid() error {
	switch {
	case g.Name == "":
		return errors.New("a generator has no name")
	case g.Edits == nil && g.Needs == "":
		return errors.New("the generator makes no edits, and does not say what it needs")
	case g.Edits != nil && g.Needs != "":
		return errors.New("the generator makes edits, so any place can run it, yet needs " + g.Needs)
	case g.Edits != nil && len(g.Files.Outputs) == 0:
		return errors.New("the generator does not say what it writes")
	case g.Files.Collection != "":
		return errors.New("the generator reads the items of a collection, which only a check does")
	}

	return nil
}

// EditsIn returns what g does to what place holds, or why it could not run: g is not
// valid, needs Dagger, or failed. Every place runs a generator with it.
func (g *Generator) EditsIn(ctx context.Context, place Place) (tree.Edits, error) {
	if err := g.Valid(); err != nil {
		return nil, err
	}

	if g.Edits == nil {
		return nil, errors.New("it needs " + g.Needs)
	}

	return g.Edits(ctx, place)
}
