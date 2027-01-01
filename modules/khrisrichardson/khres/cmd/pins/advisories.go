// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/vulnerability"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"

	"dagger/pins/floors"
	"dagger/pins/internal/dagger"
	"dagger/pins/updates"
)

// advisoriesFile is the known vulnerabilities of what the workspace pins, as
// of the revision of each database it names, which Floors applies.
const advisoriesFile = floors.File

// advisoriesFiles is what Advisories reads, the files that pin what each registered
// source reads advisories of and those that lock more of it, as advisories.gen.go joins
// them, and the one that names the private Go modules, and writes: the advisories, at
// the workspace's root. It follows the network, so no change affects it.
var advisoriesFiles = declaration.Files{
	Inputs:  slices.Concat(advisorySourceFiles, advisorySourceLocks, []string{updates.File}),
	Network: true,
	Outputs: []declaration.Output{
		{Kind: declaration.Exclusive, Paths: []string{advisoriesFile}},
	},
}

// Advisories writes advisories.json, the workspace's known vulnerabilities.
//
// It writes one section for each source of advisories an ecosystem registers,
// keyed by the source's name: the advisories of every package the workspace
// pins in that ecosystem, and of those that its lock files and its pins lock,
// from its database, with the database's revision, and what applying them
// offline needs. Its output follows the databases, not the tree, so a
// reconcile runs it only with --network, as the weekly upgrade does; the
// nightly run writes it too, and starts the upgrade when a fix it lists since
// raises a pin. Floors applies the file in every reconcile.
// +generate
// +cache="session"
func (p *Pins) Advisories(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, advisoriesFiles, &cs, &err)

	source, err := directory.Resolved(ctx, ws, advisoriesFiles)
	if err != nil {
		return nil, fmt.Errorf("find the pins: %w", err)
	}

	pinned := treedirectory.Tree{Directory: source}

	asking, err := p.asking(ctx, pinned)
	if err != nil {
		return nil, err
	}

	contents, err := advisories.Write(asking, fetch.RetryClient, pinned)
	if err != nil {
		return nil, err
	}

	return treedirectory.Edit(ctx, source, tree.Edits{tree.Write(advisoriesFile, string(contents))})
}

// asking returns ctx in which the sources of advisories read the packages of source from the
// registries that its update policy names, with the logins and certificates p was given.
func (p *Pins) asking(ctx context.Context, source tree.Tree) (context.Context, error) {
	tokens, err := p.npmTokens(ctx)
	if err != nil {
		return nil, err
	}

	if ctx, err = p.withRoots(ctx); err != nil {
		return nil, err
	}

	if ctx, err = withRegistries(ctx, source); err != nil {
		return nil, err
	}

	return settings.With(ctx, tokens.Tokens), nil
}

// withRegistries returns ctx in which what reads a package reads it from the registry, or
// the module proxies, that source's update policy names.
func withRegistries(ctx context.Context, source tree.Tree) (context.Context, error) {
	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return ctx, err
	}

	ctx = policy.With(ctx, rules)
	if rules.Env.GoProxy == "" {
		return ctx, nil
	}

	proxies, err := policy.ModuleProxies(rules.Env.GoProxy)
	if err != nil {
		return ctx, err
	}

	return vulnerability.WithProxies(ctx, proxies), nil
}

// knownVulnerabilities returns the vulnerabilities osv.dev knows of each of releases that
// has any, today and not as of advisories.json, which has what the workspace pinned then.
func knownVulnerabilities(
	ctx context.Context, releases []updates.Release,
) (map[updates.Release][]string, error) {
	return vulnerabilitiesOf(releases, func(pkgs []osv.Package) (map[osv.Package][]string, error) {
		return osv.Known(ctx, fetch.RetryClient, pkgs)
	})
}

// vulnerabilitiesOf returns those that known returns for the package of each of releases,
// which is one package for several when their pins have names of their own for it.
func vulnerabilitiesOf(
	releases []updates.Release, known func([]osv.Package) (map[osv.Package][]string, error),
) (map[updates.Release][]string, error) {
	of := map[osv.Package][]updates.Release{}

	for _, r := range releases {
		p, ok, err := osvPackage(r)
		if err != nil {
			return nil, err
		}

		if ok {
			of[p] = append(of[p], r)
		}
	}

	if len(of) == 0 {
		return map[updates.Release][]string{}, nil
	}

	vulnerable, err := known(slices.Collect(maps.Keys(of)))
	if err != nil {
		return nil, fmt.Errorf("ask osv.dev: %w", err)
	}

	ids := make(map[updates.Release][]string, len(releases))

	for p, its := range vulnerable {
		for _, r := range of[p] {
			ids[r] = its
		}
	}

	return ids, nil
}

// osvPackage returns r as osv.dev names it, and false for a kind of package whose
// vulnerabilities it does not know by the versions pinned here.
func osvPackage(r updates.Release) (osv.Package, bool, error) {
	of, err := packageurl.FromString(r.Purl)
	if err != nil {
		return osv.Package{}, false, fmt.Errorf("%q: %w", r.Purl, err)
	}

	if _, elsewhere := marker.OtherRegistry(r.Purl); elsewhere {
		return osv.Package{}, false, nil
	}

	// A Go module is of no one registry, and its name is the one that go.mod has.
	if of.Type == packageurl.TypeGolang {
		return osv.Package{Ecosystem: osv.Go, Name: r.Symbol, Version: r.Version}, true, nil
	}

	kind, ok := registry.For(of.Type, of.Namespace)
	if !ok || kind.Ecosystem == "" {
		return osv.Package{}, false, nil
	}

	return osv.Package{
		Ecosystem: kind.Ecosystem, Name: kind.PackageName(of.Namespace, of.Name), Version: r.Version,
	}, true, nil
}
