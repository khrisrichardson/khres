// A module with checks that have no control.
package main

import (
	"context"
	"dagger/partial/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

type Partial struct{}

type Item struct{}

// other is no Control, though it names a check as one does.
type other struct{ Check string }

// Files fails when a file has a problem.
// +check
func (*Partial) Files(ctx context.Context, ws *dagger.Workspace) error { return nil } // want `check Files has no control: .*"dag://#Partial.files"`

// Lint fails when an item has a problem.
// +check
func (*Item) Lint(ctx context.Context) error { return nil } // want `check Lint has no control: .*"dag://#PartialItem.lint"`

var (
	misspelled = control.Control{Check: "dag://#Partial.fils"} // want `a control names a check that this module does not have`
	unrelated  = other{Check: "dag://#Partial.files"}
)
