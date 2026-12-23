// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version a crate is pinned at is looked up, so a
// program that moves pins asks the crates.io index when it imports this package.
package pins

import (
	"context"
	"errors"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/provider"
)

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	apply.RegisterVersions("pkg:cargo/", standing(&provider.Index{}))
}

// standing returns what reads how a version of a crate stands in from.
func standing(from *provider.Index) apply.ReadVersion {
	return func(ctx context.Context, name, version string) (apply.Standing, error) {
		yanked, ok, err := from.Yanked(ctx, name, version)

		switch {
		case errors.Is(err, fetch.ErrNotFound):
			return apply.Standing{Missing: "the crates.io index has no such crate"}, nil
		case err != nil:
			return apply.Standing{}, err
		case !ok:
			return apply.Standing{Missing: "the crates.io index does not list it"}, nil
		case yanked:
			return apply.Standing{Withdrawn: "its owners yanked it"}, nil
		}

		return apply.Standing{}, nil
	}
}
