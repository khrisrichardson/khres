// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// Numerical is a Selector that picks the candidate with the highest (or lowest) dotted number.
// T is the protocol-specific carrier (e.g., *plumbing.Reference).
type Numerical[T any] struct {
	*version.Numerical

	// NameFn returns the name of a candidate.
	NameFn func(T) string
}

// Apply returns the first candidate by dotted-number order as both winner and latest.
// Names that are not dotted numbers, such as a stray "latest" tag, are skipped; it fails
// only when no candidate is numeric.
func (n *Numerical[T]) Apply(
	candidates []T, _ *regexp.Regexp,
) (selected, newest *version.Version[T], err error) {
	if len(candidates) == 0 {
		return nil, nil, errors.New("no candidates available")
	}

	sorted := make([]T, 0, len(candidates))
	for _, c := range candidates {
		// Only simple dotted numbers such as 1.10.2 are supported.
		if _, err := strconv.Atoi(strings.ReplaceAll(n.NameFn(c), ".", "")); err == nil {
			sorted = append(sorted, c)
		}
	}

	if len(sorted) == 0 {
		return nil, nil, fmt.Errorf("no numeric candidates among %d", len(candidates))
	}

	// Stable, so equal numbers keep their input order.
	slices.SortStableFunc(sorted, func(x, y T) int {
		c := compareNatural(n.NameFn(x), n.NameFn(y))
		if n.Order == version.OrderAsc {
			return c
		}

		return -c // Default to DESC
	})

	winnerData := sorted[0]
	val := n.NameFn(winnerData)

	v := &version.Version[T]{
		Value: val,
		Data:  winnerData,
	}

	return v, v, nil
}

// compareNatural compares dotted numbers segment by segment as integers, so 1.10 > 1.2.
func compareNatural(v1, v2 string) int {
	s1 := strings.Split(v1, ".")
	s2 := strings.Split(v2, ".")

	for i := 0; i < len(s1) && i < len(s2); i++ {
		n1, _ := strconv.Atoi(s1[i])

		n2, _ := strconv.Atoi(s2[i])
		if n1 != n2 {
			return n1 - n2
		}
	}

	return len(s1) - len(s2)
}
