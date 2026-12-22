// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
)

// BuiltElsewhere stands, among the patterns a Files reads, for the
// kustomizations a tool other than kustomize alone builds, whose documents
// kustomize cannot build by itself. It is open: the package that owns such a
// tool contributes what it builds, and this package names none of them.
const BuiltElsewhere = "kustomize:built-elsewhere"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{StandsIn: BuiltElsewhere, Open: true})
}

// Kustomizes returns those of roots, directories of kustomizations, that
// kustomize builds by itself: each that lies at or under nothing BuiltElsewhere
// finds in source. Only the contributions of packages the program imports are
// found, so a program that builds kustomizations imports each package that
// contributes to BuiltElsewhere.
func Kustomizes(ctx context.Context, source tree.Tree, roots []string) ([]string, error) {
	found, err := discovery.Discover(ctx, source, []string{BuiltElsewhere})
	if err != nil {
		return nil, err
	}

	var out []string

	for _, dir := range roots {
		under, err := tree.AtOrUnder(dir, found[BuiltElsewhere])
		if err != nil {
			return nil, err
		}

		if !under {
			out = append(out, dir)
		}
	}

	return out, nil
}
