// A module each of whose checks has a control, or needs none.
package main

import (
	"context"
	"dagger/controlled/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

const apiCheck = "dag://#Controlled.exportedApi"

type Controlled struct{}

type Item struct{}

// ExportedAPI fails when an interface breaks: its control is assigned.
// +check
func (*Controlled) ExportedAPI(ctx context.Context, ws *dagger.Workspace) error { return nil }

// Lint fails when an item has a problem: its control is in a literal.
// +check
func (*Item) Lint(ctx context.Context) error { return nil }

// Planted fails when a check misses a planted problem: it takes nothing.
// +check
func (*Controlled) Planted(context.Context) error { return nil }

// Unmarked is no check.
func (*Controlled) Unmarked(ws *dagger.Workspace) error { return nil }

func controls() []control.Control {
	out := []control.Control{{Check: "dag://#ControlledItem.lint"}, {Input: "planted"}}
	out[1].Check = apiCheck

	return out
}
