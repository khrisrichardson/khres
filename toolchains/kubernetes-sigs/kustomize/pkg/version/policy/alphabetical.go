// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// Alphabetical is a Selector that picks the first candidate in lexicographical order.
// T is the protocol-specific carrier (e.g., *plumbing.Reference).
type Alphabetical[T any] struct {
	*version.Alphabetical

	// NameFn returns the name of a candidate.
	NameFn func(T) string
}

// Apply returns the first candidate by name in the configured order as both winner and latest.
func (a *Alphabetical[T]) Apply(
	candidates []T, _ *regexp.Regexp,
) (selected, newest *version.Version[T], err error) {
	if len(candidates) == 0 {
		return nil, nil, errors.New("no candidates available")
	}

	sorted := slices.Clone(candidates)
	// Stable, so equal names keep their input order.
	slices.SortStableFunc(sorted, func(x, y T) int {
		c := strings.Compare(a.NameFn(x), a.NameFn(y))
		if a.Order == version.OrderDesc {
			return -c // Z-A
		}

		return c // A-Z
	})

	winner := sorted[0]
	val := a.NameFn(winner)

	// SemVer is set only when the name parses as one.
	sv, _ := semver.NewVersion(val)

	v := &version.Version[T]{
		Value:  val,
		SemVer: sv,
		Data:   winner,
	}

	return v, v, nil
}
