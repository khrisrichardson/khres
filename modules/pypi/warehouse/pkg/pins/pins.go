// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version a Python package is pinned at is looked up,
// and what knows its vulnerabilities, so a program that moves pins asks PyPI and osv.dev when
// it imports this package.
package pins

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/pypi/warehouse/pkg/pins/internal/simple"
	"github.com/khrisrichardson/khres/modules/pypi/warehouse/pkg/pins/version"
)

// purls starts the purl of a Python package.
const purls = "pkg:pypi/"

// known are the Python packages that osv.dev knows the vulnerabilities of.
var known = marked.OSV{
	Ecosystem: osv.PyPI,
	Packages:  python,
	Order:     version.Compare,
	Releases:  releases(&simple.Index{}),
}

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	advisories.Register(&advisories.Source{
		Name:        "pypi",
		Files:       marked.Files,
		Find:        known.Packages.Find,
		Outputs:     marked.Floors,
		Marks:       known.Packages.Marks,
		Pinned:      known.Packages.Pinned,
		Fetch:       known.Fetch,
		Differs:     known.Differs,
		RaiseWithin: known.RaiseWithin,
		Unread:      known.Unread,
	})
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

// releases returns what lists the releases of a package that from has, or the index that the
// update policy names in its place, and that pip can install.
func releases(
	from *simple.Index,
) func(ctx context.Context, name string) ([]marked.Release, error) {
	return func(ctx context.Context, name string) ([]marked.Release, error) {
		at, _, err := indexOf(ctx, from, name)
		if err != nil {
			return nil, err
		}

		project, err := at.Project(ctx, name)
		if errors.Is(err, fetch.ErrNotFound) {
			return nil, nil
		}

		if err != nil {
			return nil, err
		}

		out := make([]marked.Release, 0, len(project.Releases))

		for _, r := range project.Releases {
			if r.Files == 0 {
				continue
			}

			out = append(out, marked.Release{
				Version: r.Version, Withdrawn: r.Yanked || project.Quarantined,
				Early: version.IsEarly(r.Version), Published: r.Published,
			})
		}

		return out, nil
	}
}

// python returns the name of the Python package pin is of, and false for any other pin.
func python(pin *marker.Pin) (name string, ok bool) { return pin.Of("pypi", "") }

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
