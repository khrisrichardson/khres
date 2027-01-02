// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version a Python package is pinned at is looked up, so a
// program that moves pins asks PyPI when it imports this package.
package pins

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/pypi/warehouse/pkg/pins/internal/simple"

	// Registers the order of the versions.
	_ "github.com/khrisrichardson/khres/modules/pypi/warehouse/pkg/pins/version"
)

// purls starts the purl of a Python package.
const purls = "pkg:pypi/"

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	apply.RegisterVersions(purls, standing(&simple.Index{}))
}

// standing returns what reads how a version of a package stands in from, or in the index that
// the update policy names in its place. A release that its publisher withdrew a file of is
// withdrawn, since pip may no longer have one for the machine that wants it.
func standing(from *simple.Index) apply.ReadVersion {
	return func(ctx context.Context, name, version string) (apply.Standing, error) {
		at, called, err := indexOf(ctx, from, name)
		if err != nil {
			return apply.Standing{}, err
		}

		name, _, _ = strings.Cut(name, "?")
		project, err := at.Project(ctx, name)

		switch {
		case errors.Is(err, fetch.ErrNotFound):
			return apply.Standing{Missing: called + " has no such package"}, nil
		case err != nil:
			return apply.Standing{}, err
		case project.Quarantined:
			return apply.Standing{
				Withdrawn: called + " has quarantined the package, and serves no release of it",
			}, nil
		}

		release, ok := project.Of(version)

		switch {
		case !ok:
			return apply.Standing{Missing: called + " does not list it"}, nil
		case release.Files == 0:
			return apply.Standing{Missing: called + " has no file of it that pip installs"}, nil
		case release.Yanked && release.Why != "":
			return apply.Standing{
				Withdrawn: fmt.Sprintf("its publisher yanked it, saying %q", release.Why),
			}, nil
		case release.Yanked:
			return apply.Standing{Withdrawn: "its publisher yanked it"}, nil
		}

		return apply.Standing{}, nil
	}
}

// indexOf returns the index that the package name, what follows pkg:pypi/ in its purl, is read
// from, and what a message calls it: the one that the update policy of ctx names, or else from.
// A package of another index, which its purl names, is asked about nowhere: PyPI may have one
// of that name that is somebody else's.
func indexOf(
	ctx context.Context, from *simple.Index, name string,
) (at *simple.Index, called string, err error) {
	if address, elsewhere := marker.OtherRegistry(purls + name); elsewhere {
		return nil, "", fmt.Errorf("its purl names %s, and only PyPI, or the index that the update "+
			"policy names in its place, is asked", address)
	}

	if address, ok := policy.RegistryFor(ctx, purls+name); ok {
		return &simple.Index{URL: address}, address, nil
	}

	return from, "PyPI", nil
}
