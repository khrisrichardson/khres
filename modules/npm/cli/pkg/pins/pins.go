// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version an npm package is pinned at is looked
// up, so a program that moves pins asks npm's registry when it imports this
// package.
package pins

import (
	"context"
	"errors"
	"fmt"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
)

// known are the npm packages that osv.dev knows the vulnerabilities of.
var known = marked.OSV{
	Ecosystem: osv.Npm,
	Packages:  npm,
	Releases:  releases(&registry.Registry{}),
	// npm installs a deprecated version, with a warning.
	TakesWithdrawn: true,
}

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	marked.RegisterOrder(known.Packages)
	advisories.Register(&advisories.Source{
		Name:        "npm",
		Files:       marked.Files,
		Find:        known.Packages.Find,
		Outputs:     marked.Floors,
		Marks:       known.Packages.Marks,
		Pinned:      known.Packages.Pinned,
		Locks:       lock.Files,
		Locked:      locked,
		Fetch:       known.Fetch,
		RaiseWithin: known.RaiseWithin,
	})
	apply.RegisterVersions("pkg:npm/", standing(&registry.Registry{}))
}

// locked returns the packages that the locks of source lock from a registry, by name, each
// with the versions they lock.
func locked(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	files, err := source.Matching(ctx, lock.Files)
	if err != nil {
		return nil, fmt.Errorf("find the locks: %w", err)
	}

	out := map[string][]string{}

	for _, file := range lock.Own(files) {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		packages, err := lock.Packages([]byte(contents))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		for _, p := range packages {
			out[p.Name] = append(out[p.Name], p.Version)
		}
	}

	return out, nil
}

// standing returns what reads how a version of a package stands in from: one that
// was unpublished is not in it, and one that is deprecated says why.
func standing(from *registry.Registry) apply.ReadVersion {
	return func(ctx context.Context, name, version string) (apply.Standing, error) {
		doc, err := from.Document(ctx, name)
		if errors.Is(err, fetch.ErrNotFound) {
			return apply.Standing{Missing: "npm's registry has no such package"}, nil
		}

		if err != nil {
			return apply.Standing{}, err
		}

		published, ok := doc.Versions[version]

		switch {
		case !ok:
			return apply.Standing{Missing: "npm's registry does not list it"}, nil
		case published.Deprecated != "":
			return apply.Standing{
				Withdrawn: fmt.Sprintf("its publisher deprecated it, saying %q", published.Deprecated),
			}, nil
		}

		return apply.Standing{}, nil
	}
}

// releases returns what lists the versions of a package that from has.
func releases(
	from *registry.Registry,
) func(ctx context.Context, name string) ([]marked.Release, error) {
	return func(ctx context.Context, name string) ([]marked.Release, error) {
		doc, err := from.Document(ctx, name)
		if errors.Is(err, fetch.ErrNotFound) {
			return nil, nil
		}

		if err != nil {
			return nil, err
		}

		out := make([]marked.Release, 0, len(doc.Versions))
		for version, published := range doc.Versions {
			out = append(out, marked.Release{
				Version: version, Withdrawn: published.Deprecated != "",
			})
		}

		return out, nil
	}
}

// npm returns the name of the npm package pin is of, with its scope, and false for any other
// pin.
func npm(pin *marker.Pin) (name string, ok bool) { return pin.Npm() }
