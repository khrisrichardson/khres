// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package all lists this module's checks as values, for what runs them without
// Dagger. Each needs what only Dagger lists, and says what.
package all

import (
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"

	"dagger/reconcile/conflicts"
	"dagger/reconcile/marks"
	"dagger/reconcile/paths"
	"dagger/reconcile/skips"
)

// Checks returns each check.
func Checks() []*checks.Check {
	return []*checks.Check{conflicts.Check, marks.Check, paths.Check, skips.Check}
}
