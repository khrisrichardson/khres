// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version

// WithdrawnError is what a source's List returns when it was read and has versions, but
// its publisher withdrew every one, as npm deprecates and crates.io yanks. Its pins have
// nothing to move to, so they are held.
type WithdrawnError struct {
	// Detail says so in a source's own words, with the publisher's when it gave any.
	Detail string
}

// Error implements error.
func (e *WithdrawnError) Error() string {
	return e.Detail
}
