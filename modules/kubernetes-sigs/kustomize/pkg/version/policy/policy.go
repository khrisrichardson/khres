// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package policy selects one version from a list of candidates, in SemVer,
// numerical or alphabetical order.
//
// The three orders and their names are Flux's image policies, as
// image-reflector-controller's internal/policy defines them; the code is this
// repository's own, generic over what a candidate carries.
package policy

import (
	"regexp"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// Selector is the interface satisfied by each selection policy implementation.
// T is the protocol-specific carrier (e.g., *plumbing.Reference for Git).
type Selector[T any] interface {
	// Apply returns the winning version and the latest version among the candidates.
	Apply(
		candidates []T, re *regexp.Regexp,
	) (winner *version.Version[T], latest *version.Version[T], err error)
}

// New returns the Selector for the configured SemVer, Numerical or Alphabetical policy, or nil
// if none is set.
// nameFn returns the name of a candidate.
func New[T any](p *version.Policy, nameFn func(T) string) Selector[T] {
	if p == nil {
		return nil
	}

	switch {
	case p.SemVer != nil:
		return &SemVer[T]{
			SemVer: p.SemVer,
			NameFn: nameFn,
		}
	case p.Numerical != nil:
		return &Numerical[T]{
			Numerical: p.Numerical,
			NameFn:    nameFn,
		}
	case p.Alphabetical != nil:
		return &Alphabetical[T]{
			Alphabetical: p.Alphabetical,
			NameFn:       nameFn,
		}
	}

	return nil
}
