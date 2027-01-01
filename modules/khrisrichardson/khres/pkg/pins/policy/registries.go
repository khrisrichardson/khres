// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Renovate's names for the kinds of registry whose packages a rule may have read from another
// than the public one.
const (
	DatasourceNpm   = "npm"
	DatasourceCrate = "crate"
	DatasourceApk   = "apk"
)

var datasources = []string{DatasourceNpm, DatasourceCrate, DatasourceApk}

// What an address of each kind has before or after that of the registry itself, as Renovate
// writes it.
const (
	sparse        = "sparse+"
	architectures = "?arch=x86_64"
)

var (
	errOneDatasource = errors.New("registryUrls wants one of " + strings.Join(datasources, ", ") +
		" in matchDatasources, since each has a form of address of its own")
	errOneRegistry = errors.New("registryUrls wants one address")
	errAnyFile     = errors.New("registryUrls holds for a package wherever it is pinned: " +
		"leave matchFileNames out")
	errAnyDay = errors.New("registryUrls holds on any day: leave matchJsonata out")
	errOwn    = errors.New("registryUrls is for packages of the public registry: name them in " +
		"matchDepNames with no ? and what follows")
	errOneIndex = errors.New("registryUrls of apk holds for every package, since one index has " +
		"them all: leave matchDepNames out")
)

// forms are the addresses that each datasource wants, by example.
var forms = map[string]string{
	DatasourceNpm:   "https://npm.example.com/mirror",
	DatasourceCrate: sparse + "https://crates.example.com/index/",
	DatasourceApk:   "https://apk.example.com/os" + architectures,
}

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
		return "", errOneDatasource
	}

	if len(r.RegistryURLs) != 1 {
		return "", errOneRegistry
	}

	of, address := r.MatchDatasources[0], r.RegistryURLs[0]
	if strings.Contains(address, "@") {
		return "", fmt.Errorf("registryUrls: %w", errLogin)
	}

	ok := true

	switch of {
	case DatasourceCrate:
		address, ok = strings.CutPrefix(address, sparse)
	case DatasourceApk:
		address, ok = strings.CutSuffix(address, architectures)
	}

	if !ok || !isWeb(address) || strings.ContainsAny(address, "{}$ ") {
		return "", fmt.Errorf("registryUrls has no address of the form that %s wants, as %s",
			of, forms[of])
	}

	return strings.TrimSuffix(address, "/"), nil
}

// checkRegistry returns why r's datasources or its registry are none that a lookup can follow,
// or nil.
func (r *Rule) checkRegistry() error {
	for _, of := range r.MatchDatasources {
		if !slices.Contains(datasources, of) {
			return fmt.Errorf("matchDatasources %q is none of %s", of, strings.Join(datasources, ", "))
		}
	}

	if r.RegistryURLs == nil {
		return nil
	}

	if _, err := r.registry(); err != nil {
		return err
	}

	switch {
	case len(r.MatchFileNames) > 0:
		return errAnyFile
	case r.MatchJsonata != nil:
		return errAnyDay
	case r.MatchDatasources[0] == DatasourceApk && len(r.MatchDepNames) > 0:
		return errOneIndex
	case slices.ContainsFunc(r.MatchDepNames, func(n string) bool { return strings.Contains(n, "?") }):
		return errOwn
	}

	return nil
}

// datasourceOf returns Renovate's name for the kind of registry that purl's package is of, or
// "" for one that no rule names.
func datasourceOf(purl string) string {
	of, err := packageurl.FromString(purl)
	if err != nil {
		return ""
	}

	return map[string]string{
		packageurl.TypeNPM: DatasourceNpm, packageurl.TypeCargo: DatasourceCrate,
		packageurl.TypeApk: DatasourceApk,
	}[of.Type]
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
