// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package lookups holds what a lookup of a workspace's marked pins found, and compares what
// following two of them does.
package lookups

import (
	"slices"

	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// LookedUp is what a lookup of a workspace's marked pins found.
type LookedUp struct {
	// Found is what was found of each pin.
	Found []pinsreport.Found
	// Problems are what went wrong that is about no one pin.
	Problems []string
}

// Unread returns why each pin that was not looked up was not, with the Problems, or
// nothing when every one was.
func (l *LookedUp) Unread() []string {
	return slices.Concat(l.Problems, pinsreport.Unread(l.Found))
}
