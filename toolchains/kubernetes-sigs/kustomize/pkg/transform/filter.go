// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"regexp"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// FilterCandidates reduces candidates to those matching the configured filter.
//
//   - If re is non-nil, only candidates whose name (per nameFn) matches are kept.
//   - Else if filter.Equals is set, only the first exact-match candidate is kept.
//   - Otherwise the original slice is returned unchanged.
func FilterCandidates[T any](
	candidates []T, nameFn func(T) string, filter *version.Filter, re *regexp.Regexp,
) []T {
	if re != nil {
		var out []T

		for _, c := range candidates {
			if re.MatchString(nameFn(c)) {
				out = append(out, c)
			}
		}

		return out
	}

	if filter != nil && filter.Equals != nil && filter.Equals.Value != "" {
		val := filter.Equals.Value
		for _, c := range candidates {
			if nameFn(c) == val {
				return []T{c}
			}
		}

		return nil
	}

	return candidates
}
