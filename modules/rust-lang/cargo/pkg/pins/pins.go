// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version a crate is pinned at is looked up, so a
// program that moves pins asks the crates.io index when it imports this package.
package pins

import (
	"context"
	"errors"
	"net/http"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/provider"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/lock"
)

// known are the crates that osv.dev knows the vulnerabilities of.
var known = marked.OSV{
	Ecosystem: osv.CratesIO,
	Packages:  crate,
	Releases:  releases(&provider.Index{}),
	Locks:     locks,
}

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	marked.RegisterOrder(known.Packages)
	advisories.Register(&advisories.Source{
		Name:        "cargo",
		Files:       marked.Files,
		Find:        known.Packages.Find,
		Outputs:     marked.Floors,
		Marks:       known.Packages.Marks,
		Pinned:      known.Packages.Pinned,
		Fetch:       known.Fetch,
		Brings:      known.Brings,
		RaiseWithin: known.RaiseWithin,
	})
	apply.RegisterVersions("pkg:cargo/", standing(&provider.Index{}))
}

// locks returns the crates that the Cargo.lock published in version of the crate name locks,
// by name, each with the versions of it, and false when it publishes none.
func locks(ctx context.Context, client *http.Client, name, version string) (
	locked map[string][]string, ok bool, err error,
) {
	packages, err := lock.Published(ctx, client, name, version)
	if errors.Is(err, lock.ErrNone) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, err
	}

	locked = map[string][]string{}
	for _, p := range packages {
		locked[p.Name] = append(locked[p.Name], p.Version)
	}

	return locked, true, nil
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

// releases returns what lists the versions of a crate that from has.
func releases(
	from *provider.Index,
) func(ctx context.Context, name string) ([]marked.Release, error) {
	return func(ctx context.Context, name string) ([]marked.Release, error) {
		yanked, err := from.Versions(ctx, name)
		if errors.Is(err, fetch.ErrNotFound) {
			return nil, nil
		}

		if err != nil {
			return nil, err
		}

		out := make([]marked.Release, 0, len(yanked))
		for version, withdrawn := range yanked {
			out = append(out, marked.Release{Version: version, Withdrawn: withdrawn})
		}

		return out, nil
	}
}

// crate returns the name of the crate pin is of, and false for any other pin.
func crate(pin *marker.Pin) (name string, ok bool) { return pin.Of("cargo", "") }
