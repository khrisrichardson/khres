// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
)

var (
	errOneRegistry = errors.New("registryUrls wants one address")
	errAnyFile     = errors.New("registryUrls holds for a package wherever it is pinned: " +
		"leave matchFileNames out")
	errNoPublic = errors.New("registryUrls names a registry in place of a public one, and that " +
		"kind has none: each pin names its own, by repository_url in its purl")
	errAnyDay = errors.New("registryUrls holds on any day: leave matchJsonata out")
	errOwn    = errors.New("registryUrls is for packages of the public registry: name them in " +
		"matchDepNames with no ? and what follows")
)

// RegistryFor returns the address of the registry that p has the package of purl read from in
// place of the public one, with no slash at its end, and false when it names none. A package
// whose purl names another registry is read there, whatever a rule says, unless
// RegistryAliases says that it is a mirror of the public one.
func (p *Policy) RegistryFor(purl string) (address string, ok bool) {
	of := &p.Public([]marker.Pin{{Purl: purl}})[0]
	if _, elsewhere := marker.OtherRegistry(of.Purl); elsewhere {
		return "", false
	}

	for i := range p.PackageRules {
		if r := &p.PackageRules[i]; r.RegistryURLs != nil && r.matches(of) {
			// Read refused what registry cannot read.
			address, _ = r.registry()
		}
	}

	return address, address != ""
}

// publicProxy is the module proxy that Go reads modules from when nothing says otherwise.
const publicProxy = "https://" + hosts.GoProxy

// Registries returns each registry that p has packages read from in place of the public one,
// as its datasource and its address, "npm from https://npm.example.com/mirror", in order, and
// so each module proxy, "go from https://proxy.example.com". None has a login, which Read
// refuses.
func (p *Policy) Registries() []string {
	var out []string

	for i := range p.PackageRules {
		r := &p.PackageRules[i]
		if r.RegistryURLs == nil {
			continue
		}

		// Read refused what registry cannot read.
		if address, err := r.registry(); err == nil {
			out = append(out, r.MatchDatasources[0]+" from "+address)
		}
	}

	// Read refused what ModuleProxies cannot read, but an empty one, which is the public proxy.
	proxies, _ := ModuleProxies(p.Env.GoProxy)
	for _, proxy := range proxies {
		if proxy.Address != "" && proxy.Address != publicProxy {
			out = append(out, "go from "+proxy.Address)
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// registry returns the address of the registry that r has its packages read from. An error
// never repeats what r says, since it may hold a password.
func (r *Rule) registry() (string, error) {
	if len(r.MatchDatasources) != 1 {
		return "", fmt.Errorf("registryUrls wants one of %s in matchDatasources, since each has a "+
			"form of address of its own", strings.Join(registry.Datasources(), ", "))
	}

	if len(r.RegistryURLs) != 1 {
		return "", errOneRegistry
	}

	of, address := r.MatchDatasources[0], r.RegistryURLs[0]
	if strings.Contains(address, "@") {
		return "", fmt.Errorf("registryUrls: %w", errLogin)
	}

	kind, err := r.kind()
	if err != nil {
		return "", err
	}

	address, ok := kind.Mirror(address)
	if !ok || !isWeb(address) || strings.ContainsAny(address, "{}$ ") {
		return "", fmt.Errorf("registryUrls has no address of the form that %s wants, as %s",
			of, kind.Example)
	}

	return address, nil
}

// kind returns the one kind of registry that r, which has one datasource, is for. Where
// several have that datasource, it is the one whose packages are all that r names.
func (r *Rule) kind() (registry.Kind, error) {
	of := r.MatchDatasources[0]

	all := registry.ByDatasource(of)
	if len(all) == 0 {
		return registry.Kind{}, errDatasource(of)
	}

	if len(all) == 1 {
		return all[0], nil
	}

	patterns := make([]string, len(all))

	for i := range all {
		patterns[i] = all[i].Every()
		start := strings.TrimSuffix(patterns[i], "**")

		other := func(name string) bool { return !strings.HasPrefix(name, start) }
		if len(r.MatchDepNames) > 0 && !slices.ContainsFunc(r.MatchDepNames, other) {
			return all[i], nil
		}
	}

	return registry.Kind{}, fmt.Errorf("registryUrls is for one registry, and %s is the datasource "+
		"of several: name the packages of one in matchDepNames, as %s", of,
		strings.Join(patterns, " or "))
}

// errDatasource returns why of is no kind of registry that a rule can name.
func errDatasource(of string) error {
	return fmt.Errorf("matchDatasources %q is none of %s", of,
		strings.Join(registry.Datasources(), ", "))
}

// checkRegistry returns why r's datasources or its registry are none that a lookup can follow,
// or nil.
func (r *Rule) checkRegistry() error {
	for _, of := range r.MatchDatasources {
		if len(registry.ByDatasource(of)) == 0 {
			return errDatasource(of)
		}
	}

	if r.RegistryURLs == nil {
		return nil
	}

	if _, err := r.registry(); err != nil {
		return err
	}

	kind, err := r.kind()
	if err != nil {
		return err
	}

	every := []string{kind.Every()}

	switch {
	case len(kind.Hosts) == 0:
		return errNoPublic
	case len(r.MatchFileNames) > 0:
		return errAnyFile
	case r.MatchJsonata != nil:
		return errAnyDay
	case kind.Whole && len(r.MatchDepNames) > 0 && !slices.Equal(r.MatchDepNames, every):
		return fmt.Errorf("registryUrls holds for every package of a registry whose one index has "+
			"them all: leave matchDepNames out, or have it name %s alone", every[0])
	case slices.ContainsFunc(r.MatchDepNames, func(n string) bool { return strings.Contains(n, "?") }):
		return errOwn
	}

	return nil
}

// datasourceOf returns Renovate's name for the kind of registry that purl's package is of, or
// "" for one that no rule names.
func datasourceOf(purl string) string {
	kind, _ := registry.Of(purl)

	return kind.Datasource
}

// policyKey is the key of a context's policy.
type policyKey struct{}

// With returns ctx in which what reads a registry reads the one that p names for a package.
func With(ctx context.Context, p *Policy) context.Context {
	return context.WithValue(ctx, policyKey{}, p)
}

// RegistryFor returns what the policy that With gave ctx says of purl, and false without one.
func RegistryFor(ctx context.Context, purl string) (address string, ok bool) {
	if p, given := ctx.Value(policyKey{}).(*Policy); given && p != nil {
		return p.RegistryFor(purl)
	}

	return "", false
}
