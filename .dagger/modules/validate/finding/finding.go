// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package finding holds what a check of this module found, as each check's
// package returns it and the module's receipts take it.
package finding

// A Finding is what a check found by Rule, at URI: a path of the workspace, or a
// Dagger function's link.
type Finding struct {
	URI, Rule, Message string
}
