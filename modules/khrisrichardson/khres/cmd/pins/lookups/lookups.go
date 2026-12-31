// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package lookups holds what a lookup of a workspace's marked pins found, and compares what
// following two of them does.
package lookups

import (
	"fmt"
	"slices"

	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// LookedUp is what a lookup of a workspace's marked pins found.
type LookedUp struct {
	// Found is what was found of each pin.
	Found []pinsreport.Found
	// Problems are what went wrong that is about no one pin.
	Problems []string
	// InternalHosts are the hosts at internal addresses that no marker names and the
	// lookup asked, each with the registry that led to it.
	InternalHosts []string
	// Ignored are why each kind of setting of the .npmrc given that could be meant to count
	// does not.
	Ignored []string
	// UnusedRoots are the hosts that a root certificate was given for and that no marker
	// names as a registry, nor any of those as the one that issues its tokens.
	UnusedRoots []string
}

// Skipped returns the packages that nothing was asked about since something else moves
// them, each with why, once each and in their order.
func (l *LookedUp) Skipped() []string {
	var skipped []string

	for i := range l.Found {
		f := &l.Found[i]
		if f.State != pinsreport.Skipped {
			continue
		}

		says := fmt.Sprintf("%s at %s: %s", f.Pin.Named(), f.Pin.Version, f.Why)
		if !slices.Contains(skipped, says) {
			skipped = append(skipped, says)
		}
	}

	return skipped
}

// Unread returns why each pin that was not looked up was not, with the Problems, or
// nothing when every one was.
func (l *LookedUp) Unread() []string {
	return slices.Concat(l.Problems, pinsreport.Unread(l.Found))
}
