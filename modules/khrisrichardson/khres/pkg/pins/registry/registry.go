// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package registry says what kind of registry the packages of each type of purl are of: which
// is the public one, and how Renovate looks a package up there or in another of the kind.
//
// npm's, crates.io, PyPI, Wolfi's and servers of Helm charts are registered here. A package
// that pins what another registry has, such as RubyGems', registers it with Register in its
// init, so a program that imports it reads and moves those pins as it does these. Images, Go
// modules and what a Git server holds have no one registry, and are looked up in a way of
// their own.
package registry

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
)

// Kind is the kind of registry that the packages of a type of purl are of.
type Kind struct {
	// Type is the type of the purls of its packages, as pypi, and Namespace the one
	// namespace of theirs that it has, or empty when it has every one.
	Type, Namespace string
	// Hosts are those of the public registry, the one that answers for a package first. Another
	// host is another registry, where a package of the same name may be someone else's. A kind
	// with no public registry, as Helm's, has none: each pin names its own in its purl, by
	// repository_url, and is looked up there.
	Hosts []string
	// Datasource is Renovate's name for the kind of registry, and Versioning for how the
	// versions of its packages order, or empty for the one that the datasource has. Kinds of
	// one Type may share a datasource, as Alpine's and Wolfi's do: a rule that names it is for
	// the packages of each, and one for those of a single kind names them too, by Every.
	Datasource, Versioning string
	// Address is where Renovate asks it, or empty for where the datasource does by itself.
	Address string
	// Name returns what Renovate calls a package by the namespace and the name of its purl.
	// Without it, that is the two with a slash between them.
	Name func(namespace, name string) string
	// Ecosystem is what osv.dev calls the packages of the public registry, as PyPI, or empty
	// when it knows none of their vulnerabilities. It is asked by the name that Renovate has
	// for a package, and never about one of another registry.
	Ecosystem string
	// Form returns the one form of a package's name, where the registry takes several for the
	// same package, as PyPI does jaraco.context for jaraco-context. Another form in a pin is
	// refused, since what is known of the package goes by this one. It leaves a name
	// that it returned as it is, or no name would do. Without it, each name is a package of
	// its own.
	Form func(name string) string
	// Before and After are what Renovate writes around the address of a registry of this
	// kind, as sparse+ before one of crates, and Example is one with both, for an error.
	Before, After, Example string
	// Whole is true of a registry that has one index of all its packages, so another in its
	// place is for every package of it.
	Whole bool
	// Undated is true of a kind that never says when a version was published, whose pins then
	// wait until a rule lets them move without a date. One that says so of some versions needs
	// nothing here, since a version without a date waits as it is.
	Undated bool
}

// ways are the types of purl whose packages are of no one registry, which pins are looked
// up by other means for.
var ways = []string{
	packageurl.TypeOCI, packageurl.TypeGithub, packageurl.TypeBitbucket, packageurl.TypeGeneric,
	packageurl.TypeGolang, packageurl.TypeDocker,
}

// Renovate's names for the kinds registered here.
const (
	Npm   = "npm"
	Crate = "crate"
	PyPI  = "pypi"
	Apk   = "apk"
	Helm  = "helm"
)

// Renovate's names for where the pins of ways are looked up. Custom starts the name of each
// datasource that Renovate has from its configuration.
const (
	Images         = "docker"
	Modules        = "go"
	GitHubTags     = "github-tags"
	GitHubReleases = "github-releases"
	GitTags        = "git-tags"
	GitRefs        = "git-refs"
	Custom         = "custom."
)

// datasources are those of ways, each with how the purl of a pin that it is for starts.
var datasources = map[string]string{
	Images: "pkg:oci", Modules: "pkg:golang", GitHubTags: "pkg:github", GitHubReleases: "pkg:github",
	GitTags: "pkg:generic", GitRefs: "pkg:generic",
}

// elsewhere are the public hosts of those of ways that have one.
var elsewhere = map[string][]string{
	packageurl.TypeGithub: {"github.com"},
	packageurl.TypeGolang: {hosts.GoProxy},
}

// ofPurl matches a type of purl, and ofHost a host, with a port or without, in lower case.
var (
	ofPurl = regexp.MustCompile(`^[a-z][a-z0-9.+-]*$`)
	ofHost = regexp.MustCompile(`^[a-z0-9_.-]+(:\d+)?$`)
)

// osv.dev's names for them, as its own package has them too. That is not imported here, since
// each module that reads a marker would then require it.
const (
	osvNpm    = "npm"
	osvCrates = "crates.io"
	osvPyPI   = "PyPI"
	osvWolfi  = "Wolfi"
)

// cratesIO is the host that names the registry of crates.
const cratesIO = "crates.io"

// separators are what the name of a Python package may have between its words.
var separators = regexp.MustCompile(`[-_.]+`)

// architectures is what Renovate writes after the address of an index of apk packages. Every
// architecture of Wolfi's has the same versions.
const architectures = "?arch=x86_64"

// kinds are those registered, those here first, and invalid the errors of those Register
// refused.
var (
	kinds   = known()
	invalid []error
)

// known returns the registries whose packages this library reads.
func known() []Kind {
	return []Kind{
		{
			Type: packageurl.TypeNPM, Hosts: []string{hosts.Npm}, Datasource: Npm,
			Ecosystem: osvNpm, Example: "https://npm.example.com/mirror",
		},
		{
			Type: packageurl.TypeCargo, Hosts: []string{cratesIO, hosts.CratesIndex, "static.crates.io"},
			Datasource: Crate, Ecosystem: osvCrates, Before: "sparse+", After: "/",
			Example: "sparse+https://crates.example.com/index/",
		},
		{
			Type: packageurl.TypePyPi, Hosts: []string{hosts.PyPI, "files.pythonhosted.org"},
			Datasource: PyPI, Ecosystem: osvPyPI, Form: normalized,
			Example: "https://python.example.com/simple",
		},
		{
			Type: packageurl.TypeApk, Namespace: "wolfi", Hosts: []string{hosts.Wolfi},
			Datasource: Apk, Ecosystem: osvWolfi, Address: hosts.WolfiRepository + architectures,
			Name:  func(_, name string) string { return name },
			After: architectures, Example: "https://apk.example.com/os" + architectures, Whole: true,
		},
		{
			Type: packageurl.TypeHelm, Datasource: Helm, Example: "https://charts.example.com/stable",
		},
	}
}

// normalized returns the one form that PyPI lists the package name under, as its packaging
// standard says: in lower case, with one dash between its words. What asks for another is sent
// there, and osv.dev's records have no other.
func normalized(name string) string {
	return strings.ToLower(separators.ReplaceAllString(name, "-"))
}

// Register registers k. A package calls it in its init, where no error can be returned, so
// Invalid returns why a k is refused: it can't be told from one that is registered, or would
// be asked in a way that is not its own to choose.
func Register(k Kind) { //nolint:gocritic // an init gives it a literal, once
	if err := check(&k, kinds); err != nil {
		invalid = append(invalid, fmt.Errorf("register the registry of %s: %w", k.packages(), err))

		return
	}

	kinds = append(kinds, k)
}

// Packages returns how the purl of a package of each registered kind starts, as pkg:npm.
func Packages() []string {
	packages := make([]string, 0, len(kinds))
	for i := range kinds {
		packages = append(packages, kinds[i].packages())
	}

	return packages
}

// Invalid returns why each registry that Register refused is, or nil. A package whose pins
// would be read without one that it counts on asks for it first.
func Invalid() error { return errors.Join(invalid...) }

// check returns why k can't be registered beside others, or nil.
func check(k *Kind, others []Kind) error {
	if err := sound(k); err != nil {
		return err
	}

	return apart(k, others)
}

// sound returns what is wrong with k by itself, or nil.
func sound(k *Kind) error {
	switch {
	case !ofPurl.MatchString(k.Type):
		return fmt.Errorf("its type %q is no type of purl: write one of lower-case letters, digits, "+
			"dots, pluses and dashes that starts with a letter, as pypi", k.Type)
	case slices.Contains(ways, k.Type):
		return errors.New("packages of that type are of no one kind of registry")
	case slices.ContainsFunc(k.Hosts, isNoHost):
		return errors.New("it wants each host of the registry in lower case, and no address: " +
			"write one as rubygems.org")
	case k.Datasource == "":
		return errors.New("it names no datasource of Renovate's")
	case k.Ecosystem != "" && len(k.Hosts) == 0:
		return errors.New("osv.dev knows the packages of a public registry, and it has none")
	}

	if err := free(k); err != nil {
		return err
	}

	// What Renovate is told to ask can't be a host that no one would know the registry by.
	if k.Address != "" {
		at, err := url.Parse(strings.TrimPrefix(k.Address, k.Before))
		if err != nil || at.Scheme != "https" || at.User != nil || !slices.Contains(k.Hosts, at.Host) {
			return errors.New("its address is not one by https at a host of its own")
		}
	}

	if _, ok := k.Mirror(k.Example); !ok {
		return errors.New("its example is not of the form that it says an address has")
	}

	return nil
}

// free returns why the datasource or a host of k is one that pins of ways are looked up by,
// or nil. What names it, a rule or an alias, would be about those pins too.
func free(k *Kind) error {
	of, taken := datasources[k.Datasource]
	if strings.HasPrefix(k.Datasource, Custom) {
		of, taken = "pkg:"+packageurl.TypeGeneric, true
	}

	if taken {
		return fmt.Errorf("its datasource %s is what pins of %s are looked up by: write the pins as "+
			"those, or name the datasource that Renovate has for this kind alone", k.Datasource, of)
	}

	for _, way := range slices.Sorted(maps.Keys(elsewhere)) {
		for _, host := range elsewhere[way] {
			if slices.Contains(k.Hosts, host) {
				return fmt.Errorf("its host %s is where pins of pkg:%s are looked up: write the pins as "+
					"those, or name the host that only this registry has", host, way)
			}
		}
	}

	return nil
}

// apart returns why k can't be told from one of others, or nil.
func apart(k *Kind, others []Kind) error {
	for i := range others {
		o := &others[i]

		switch {
		case o.Type == k.Type && (o.Namespace == k.Namespace || o.Namespace == "" || k.Namespace == ""):
			return fmt.Errorf("%s is registered already", o.packages())
		case o.Datasource == k.Datasource && o.Type != k.Type:
			// A rule for the one datasource would be about packages that have nothing in common.
			return fmt.Errorf("its datasource %s is that of %s", k.Datasource, o.packages())
		case slices.ContainsFunc(k.Hosts, func(h string) bool { return slices.Contains(o.Hosts, h) }):
			return fmt.Errorf("a host of it is one of %s", o.packages())
		}
	}

	return nil
}

// isNoHost reports whether host is not a host alone, in lower case.
func isNoHost(host string) bool {
	return !ofHost.MatchString(host)
}

// Of returns the kind of registry that the package of purl is of, whatever registry purl
// names, and false when none is registered for it.
func Of(purl string) (Kind, bool) {
	of, err := packageurl.FromString(purl)
	if err != nil {
		return Kind{}, false
	}

	return For(of.Type, of.Namespace)
}

// For is Of for the purls of a type and a namespace.
func For(kind, namespace string) (Kind, bool) {
	for i := range kinds {
		if k := &kinds[i]; k.Type == kind && (k.Namespace == "" || k.Namespace == namespace) {
			return *k, true
		}
	}

	return Kind{}, false
}

// PublicHosts returns the hosts of the public registry of the purls of a type and a
// namespace, or none when they have no such registry. Those of GitHub and of Go modules, of
// which no kind is registered, are among them.
func PublicHosts(kind, namespace string) []string {
	if k, ok := For(kind, namespace); ok {
		return k.Hosts
	}

	return elsewhere[kind]
}

// Has reports whether the registry of a package of that type of purl is registered. It may be
// of a type that the specification of purl only proposes, as helm.
func Has(kind string) bool {
	for i := range kinds {
		if kinds[i].Type == kind {
			return true
		}
	}

	return false
}

// ByDatasource returns the kinds of registry that Renovate calls datasource, in the order
// they were registered.
func ByDatasource(datasource string) []Kind {
	var out []Kind

	for i := range kinds {
		if kinds[i].Datasource == datasource {
			out = append(out, kinds[i])
		}
	}

	return out
}

// Datasources returns Renovate's names for the kinds of registry, each once, in the order
// they were registered.
func Datasources() []string {
	var out []string

	for i := range kinds {
		if of := kinds[i].Datasource; !slices.Contains(out, of) {
			out = append(out, of)
		}
	}

	return out
}

// Hosts returns the hosts of every public registry, in the order they were registered.
func Hosts() []string {
	var out []string
	for i := range kinds {
		out = append(out, kinds[i].Hosts...)
	}

	return out
}

// PackageName returns what Renovate calls the package of that namespace and name.
func (k *Kind) PackageName(namespace, name string) string {
	if k.Name != nil {
		return k.Name(namespace, name)
	}

	return strings.TrimPrefix(namespace+"/"+name, "/")
}

// Mirror returns the address of the registry that written, which Renovate would read, is the
// address of, without what Renovate writes around it and with no slash at its end. It is
// false for one that has not the form.
func (k *Kind) Mirror(written string) (address string, ok bool) {
	address, ok = strings.CutPrefix(written, k.Before)
	if !ok {
		return "", false
	}

	// An address is the same with and without the slash at its end.
	address, ok = strings.CutSuffix(address, strings.TrimPrefix(k.After, "/"))

	return strings.TrimSuffix(address, "/"), ok && address != ""
}

// Written returns address, that of a registry of this kind with no slash at its end, as
// Renovate reads it.
func (k *Kind) Written(address string) string { return k.Before + address + k.After }

// Every returns the pattern that the purl of each package of k matches and that of no other
// kind does, as pkg:apk/wolfi/**.
func (k *Kind) Every() string { return k.packages() + "/**" }

// packages returns the start of the purls of k's packages, as pkg:apk/wolfi.
func (k *Kind) packages() string {
	return strings.TrimSuffix("pkg:"+k.Type+"/"+k.Namespace, "/")
}
