// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version an npm package is pinned at is looked
// up, so a program that moves pins asks npm's registry when it imports this
// package.
package pins

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"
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
		Differs:     known.Differs,
		RaiseWithin: known.RaiseWithin,
	})
	apply.RegisterVersions("pkg:npm/", standing(&registry.Registry{}))
}

// locked returns the packages that the locks of source lock from npm's own registry, by name,
// each with the versions they lock. It leaves out those of any other, which osv.dev is not to
// be asked about.
func locked(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	locks, err := lock.In(ctx, source)
	if err != nil {
		return nil, err
	}

	out := map[string][]string{}

	for i := range locks {
		for _, p := range locks[i].Packages {
			out[p.Name] = append(out[p.Name], p.Version)
		}
	}

	return out, nil
}

// standing returns what reads how a version of a package stands in from: one that
// was unpublished is not in it, and one that is deprecated says why.
func standing(from *registry.Registry) apply.ReadVersion {
	return func(ctx context.Context, name, version string) (apply.Standing, error) {
		at, called, name, err := registryOf(ctx, from, name)
		if err != nil {
			return apply.Standing{}, err
		}

		doc, err := at.Document(ctx, name)
		if errors.Is(err, fetch.ErrNotFound) {
			return apply.Standing{Missing: called + " has no such package"}, nil
		}

		if err != nil {
			return apply.Standing{}, err
		}

		published, ok := doc.Versions[version]

		switch {
		case !ok:
			return apply.Standing{Missing: called + " does not list it"}, nil
		case published.Deprecated != "":
			return apply.Standing{
				Withdrawn: fmt.Sprintf("its publisher deprecated it, saying %q", published.Deprecated),
			}, nil
		}

		return apply.Standing{}, nil
	}
}

// registryOf returns the registry that rest, what follows pkg:npm/ in a package's purl, is
// of, with the token that ctx has for it, what a message calls it, and the package's name. It
// is npm's own, from, or the one that a repository_url names, which is asked with a token
// alone: npm's own may have a package of that name too, which is another's. In place of npm's
// own it is the one that the update policy of ctx names, and npm's is not asked.
func registryOf(
	ctx context.Context, from *registry.Registry, rest string,
) (at *registry.Registry, called, name string, err error) {
	name, qualifiers, _ := strings.Cut(rest, "?")

	pin := marker.Pin{Purl: "pkg:npm/" + rest}
	if scoped, ok := strings.CutPrefix(rest, "@"); ok {
		pin.Purl = "pkg:npm/%40" + scoped
	}

	address, ok := pin.NpmRegistry()
	if !ok {
		return nil, "", "", fmt.Errorf("%s is from no registry that is asked", rest)
	}

	mirror, mirrored := policy.RegistryFor(ctx, pin.Purl)
	if mirrored {
		address = mirror
	}

	token, has, err := settings.From(ctx).Of(address)
	if err != nil {
		return nil, "", "", err
	}

	if mirrored {
		return &registry.Registry{URL: mirror, Token: token, TokenOnly: true}, mirror, name, nil
	}

	if _, elsewhere := marker.OtherRegistry(pin.Purl); qualifiers == "" || !elsewhere {
		own := *from
		own.Token = cmp.Or(token, from.Token)

		return &own, "npm's registry", name, nil
	}

	if !has {
		return nil, "", "", fmt.Errorf("%s is asked with a token alone, and the .npmrc given "+
			"has none for it", address)
	}

	return &registry.Registry{URL: address, Token: token}, address, name, nil
}

// releases returns what lists the versions of a package that from has.
func releases(
	from *registry.Registry,
) func(ctx context.Context, name string) ([]marked.Release, error) {
	return func(ctx context.Context, name string) ([]marked.Release, error) {
		at, _, name, err := registryOf(ctx, from, name)
		if err != nil {
			return nil, err
		}

		doc, err := at.Document(ctx, name)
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
				Published: doc.Time[version],
			})
		}

		return out, nil
	}
}

// npm returns the name of the npm package pin is of, with its scope, and false for any other
// pin.
func npm(pin *marker.Pin) (name string, ok bool) { return pin.Npm() }
