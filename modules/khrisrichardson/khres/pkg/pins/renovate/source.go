// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package renovate

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// source is where Renovate looks a pin up, and what it is told the pin is at.
type source struct {
	// registry is the host that answers.
	registry string
	// datasource, name, url and versioning are Renovate's names for the kind of registry,
	// the package there, its address and how its versions order. The last two are empty
	// where Renovate's own are right.
	datasource, name, url, versioning string
	// value and digest are the version, and what fixes its content.
	value, digest string
	// barred are the hosts of the public registry of the package, when the update policy names
	// another in its place. A mirror may send Renovate to one, and none is to be asked.
	barred []string
	// undated is true of a registry that does not say when a version was published.
	undated bool
}

// images is the datasource of the images of a registry, npm that of npm packages, and modules
// that of Go modules.
const (
	images  = "docker"
	npm     = "npm"
	modules = "go"
)

// wolfi is the index of Wolfi's packages. Every architecture has the same versions.
const wolfi = hosts.WolfiRepository + wolfiQuery

// wolfiQuery is what Renovate has after the address of an index of Wolfi's packages.
const wolfiQuery = "?arch=x86_64"

// sourceOf returns where p is looked up, and why nowhere when it is. That is never at another
// registry than the one its purl names, or says that it is downloaded from, where the same
// name is another package. An npm package of another registry than npm's own is looked up
// there when p has its Registry. A Go module is looked up at proxies, those that rules, the
// update policy, names, or at the public one, and a package of the public registry of its
// type at the one that rules names in its place, if any.
func sourceOf(p *Pin, rules *policy.Policy, proxies []policy.ModuleProxy) (source, error) {
	if p.Module != "" {
		if p.Untold != nil {
			return source{}, p.Untold
		}

		return source{
			registry: moduleRegistry(proxies), datasource: modules, name: p.Module, value: p.Version,
		}, nil
	}

	of, err := packageurl.FromString(p.Purl)
	if err != nil {
		return source{}, fmt.Errorf("%q: %w", p.Purl, err)
	}

	name := strings.TrimPrefix(of.Namespace+"/"+of.Name, "/")

	if address, elsewhere := marker.OtherRegistry(p.Purl); elsewhere {
		return elsewhereSource(p, name, of.Type, address)
	}

	if address, ok := p.Archive(); ok {
		return archiveSource(p, address)
	}

	if address, ok := rules.RegistryFor(p.Purl); ok {
		return mirrorSource(p, name, of.Type, address)
	}

	switch of.Type {
	case packageurl.TypeOCI:
		return imageSource(p)
	case packageurl.TypeNPM:
		return source{
			registry: hosts.Npm, datasource: npm, name: name, value: p.Version,
		}, nil
	case packageurl.TypeCargo:
		return source{
			registry: "crates.io", datasource: "crate", name: name, value: p.Version,
		}, nil
	case packageurl.TypeGithub:
		if p.Untold != nil {
			return source{}, p.Untold
		}

		return gitHubSource(p, name, of.Qualifiers.Map()["file_name"] != "")
	case packageurl.TypeApk:
		if of.Namespace == "wolfi" {
			return source{
				registry: hosts.Wolfi, datasource: "apk", name: of.Name, url: wolfi,
				value: p.Version,
			}, nil
		}
	}

	if address, ok := p.GitRepository(); ok {
		return gitSource(p, address)
	}

	return source{}, fmt.Errorf("no registry Renovate reads has %s", p.Purl)
}

// mirrorSource returns where p, a pin of the package name of kind, a purl's type, is looked up
// at address, the registry that the update policy names in place of the public one.
func mirrorSource(p *Pin, name, kind, address string) (source, error) {
	at, err := url.Parse(address)
	if err != nil {
		return source{}, fmt.Errorf("%s: %w", p.Purl, err)
	}

	from := source{
		registry: at.Host, datasource: npm, name: name, url: address, value: p.Version,
		barred: slices.DeleteFunc(marker.PublicHosts(p.Purl), func(host string) bool {
			return host == at.Host
		}),
	}

	switch kind {
	case packageurl.TypeCargo:
		from.datasource, from.url = policy.DatasourceCrate, "sparse+"+address+"/"
	case packageurl.TypeApk:
		from.datasource, from.url = policy.DatasourceApk, address+wolfiQuery
		from.name = path.Base(name)
	}

	return from, nil
}

// moduleRegistry returns the host that answers of Go modules when proxies are asked: the first
// of them, or the public one. Where none is, it is what Go calls that.
func moduleRegistry(proxies []policy.ModuleProxy) string {
	if named := proxyHosts(proxies); len(named) > 0 {
		return named[0]
	}

	switch {
	case len(proxies) == 0:
		return hosts.GoProxy
	case proxies[0].Direct:
		return "direct"
	default:
		return "off"
	}
}

// proxyHosts returns the hosts of proxies, in their order.
func proxyHosts(proxies []policy.ModuleProxy) []string {
	var named []string

	for _, proxy := range proxies {
		if at, err := url.Parse(proxy.Address); err == nil && at.Host != "" {
			named = append(named, at.Host)
		}
	}

	return named
}

// elsewhereSource returns where p, a pin of the package name of kind, a purl's type, that is
// from address and not from the public registry of its type, is looked up, and why nowhere
// when it is.
func elsewhereSource(p *Pin, name, kind, address string) (source, error) {
	switch {
	case p.Registry != "":
		return npmSource(p, name)
	case p.Untold != nil:
		return source{}, p.Untold
	case kind == packageurl.TypeNPM:
		return source{}, fmt.Errorf("it is from %s, and only npm's own registry is asked "+
			"without a token: give the one for it in an .npmrc, or say in the update policy, by "+
			"registryAliases, that it mirrors npm's, or by enabled: false that something else "+
			"moves it", address)
	}

	return source{}, fmt.Errorf("it is from %s, and only the public registry of %s is "+
		"asked: say in the update policy, by registryAliases, that it mirrors that one, or by "+
		"enabled: false that something else moves it", address, kind)
}

// npmSource returns where the npm package name that p pins is looked up in p's Registry.
func npmSource(p *Pin, name string) (source, error) {
	at, err := url.Parse(p.Registry)
	if err != nil {
		return source{}, fmt.Errorf("%s: %w", p.Purl, err)
	}

	return source{
		registry: at.Host, datasource: npm, name: name, url: p.Registry, value: p.Version,
	}, nil
}

// imageSource returns where the image p pins is looked up.
func imageSource(p *Pin) (source, error) {
	repository, ok := p.Repository()
	if !ok {
		return source{}, fmt.Errorf("%s names no repository_url", p.Purl)
	}

	registry, _, _ := strings.Cut(repository, "/")

	s := source{
		registry: registry, datasource: images, name: repository, value: p.Version, undated: true,
	}
	if p.Digest != "" {
		s.digest = p.Algorithm + ":" + p.Digest
	}

	return s, nil
}

// newestFile is the file that names the newest version, beside the archive of that version.
const newestFile = "VERSION"

// archiveSource returns where the archive p pins is looked up. No registry lists what a host
// outside GitHub serves, so what is newer is what newestFile beside it says, as
// https://example.com/latest/VERSION for https://example.com/latest/x.zip.
func archiveSource(p *Pin, address string) (source, error) {
	at, err := url.Parse(address)
	if err != nil {
		return source{}, fmt.Errorf("%s: %w", p.Purl, err)
	}

	return source{
		registry: at.Host, datasource: "custom." + newestDatasource, name: path.Base(at.Path),
		value: p.Version, url: at.ResolveReference(&url.URL{Path: newestFile}).String(),
		undated: true,
	}, nil
}

// digits finds a number, which every version has and a branch's name is taken to lack.
var digits = regexp.MustCompile(`\d`)

// gitRefs is the datasource of the branches and tags of any Git repository, and gitTags
// that of its tags alone, which orders them. Git says of neither when it was made.
const (
	gitRefs = "git-refs"
	gitTags = "git-tags"
)

// gitSource returns where p, a pin of the Git repository at address on a host other than
// GitHub, is looked up: among its tags, or its branches when p is of one.
func gitSource(p *Pin, address string) (source, error) {
	if p.Untold != nil {
		return source{}, p.Untold
	}

	at, err := url.Parse(address)
	if err != nil {
		return source{}, fmt.Errorf("%s: %w", p.Purl, err)
	}

	s := source{
		registry: at.Host, datasource: gitTags, name: address, value: p.Version,
		versioning: versioningOf(p.Version), undated: true,
	}

	commit, tagged := p.TagCommit()
	if s.digest = commit; tagged && !digits.MatchString(p.Version) {
		s.datasource = gitRefs
	}

	return s, nil
}

// gitHubSource returns where p, a pin of the GitHub repository name, is looked up: among
// its releases for a file of one, and its tags or its branches for any other.
func gitHubSource(p *Pin, name string, file bool) (source, error) {
	s := source{
		registry: "github.com", datasource: "github-tags", name: name,
		value: p.Version, versioning: versioningOf(p.Version),
	}

	switch commit, tagged := p.TagCommit(); {
	case file:
		s.datasource = "github-releases"
	case tagged:
		s.digest = commit

		if p.Branch || !digits.MatchString(p.Version) {
			s.datasource, s.name, s.undated = gitRefs, "https://github.com/"+name, true
		}
	case p.Digest != "":
		if p.Tag == "" {
			return source{}, fmt.Errorf("no tag of github.com/%s names commit %s, so what is newer "+
				"is unknown", name, p.Digest)
		}

		s.value, s.digest, s.versioning = p.Tag, p.Digest, versioningOf(p.Tag)
	}

	return s, nil
}

// named matches a version after the name of what it is a version of, as
// codeql-bundle-v2.27.7 or k8s/v1.2.3. The name may hold digits, and ends in none.
var named = regexp.MustCompile(`^(.*?[^\d.])??(v?)\d+\.\d+\.\d+$`)

// versioningOf returns how the versions of the series tag is one of order, or nothing for
// one with no name before it. A repository may release several series, and a tag of
// another is not a newer version.
func versioningOf(tag string) string {
	m := named.FindStringSubmatch(tag)
	if len(m) < 3 || m[1] == "" {
		return ""
	}

	return `regex:^` + regexp.QuoteMeta(m[1]+m[2]) + `(?<major>\d+)\.(?<minor>\d+)\.(?<patch>\d+)$`
}

// release matches the numbers of a release, after a v or a name.
var release = regexp.MustCompile(`^((?:.*?[^\d.])??\d+\.\d+)\.\d+`)

// patchVersioning returns how the patches of the series tag is one of order, each as a
// minor release, or nothing for a tag that is no patch. Renovate offers the newest version
// of each minor release and no other, so this has it offer every patch.
func patchVersioning(tag string) string {
	at := release.FindStringSubmatch(tag)
	if at == nil {
		return ""
	}

	// What follows the patch, as -alpine, says which variant it is, and stays.
	variant := strings.TrimPrefix(tag, at[0])
	if strings.HasPrefix(variant, ".") {
		return ""
	}

	return `regex:^` + regexp.QuoteMeta(at[1]) + `\.(?<minor>\d+)` + regexp.QuoteMeta(variant) + `$`
}

// allowed returns the versions p may move to, as Renovate reads allowedVersions, and
// nothing when it may move to any. A pin the policy gives no range moves to patches
// only. One whose version has no patch number stays, as does a Wolfi package, whose
// version ends in a build number that is no patch.
func allowed(p *Pin, from *source, update *policy.Update) string {
	if p.Module != "" {
		return allowedModule(p, update.AllowedVersions)
	}

	switch at := release.FindStringSubmatch(from.value); {
	case update.AllowedVersions == "*", p.Branch, !digits.MatchString(from.value):
		return ""
	case update.AllowedVersions != "":
		return update.AllowedVersions
	case at == nil || strings.HasPrefix(p.Purl, "pkg:apk/"):
		return "/^" + regexp.QuoteMeta(from.value) + "$/"
	default:
		return "/^" + regexp.QuoteMeta(at[1]) + `\./`
	}
}

// allowedModule is allowed for p, a requirement of a Go module. It moves to a version Go
// lists: Renovate offers the ones a module's authors withdrew too.
func allowedModule(p *Pin, allowed string) string {
	patches := ""
	if at := release.FindStringSubmatch(p.Version); len(at) > 1 {
		patches = at[1] + "."
	}

	to := []string{regexp.QuoteMeta(p.Version)}

	newer := p.Newer
	if allowed != "" && allowed != "*" {
		newer = p.Within
	}

	for _, version := range newer {
		if allowed != "" || patches != "" && strings.HasPrefix(version, patches) {
			to = append(to, regexp.QuoteMeta(version))
		}
	}

	return "/^(?:" + strings.Join(to, "|") + ")$/"
}

// anotherModule is why a requirement of a Go module does not move to a new major version.
const anotherModule = "it is another module: a new major version has a path of its own"

// unlisted is why a requirement does not move to a version of its own module.
const unlisted = "Go does not list it: its authors withdrew it, or it is from before Go modules"

// barred returns why the requirement p cannot move to version, whatever the policy
// allows, or nothing when it can.
func barred(p *Pin, version string) string {
	switch {
	case p.Module == "" || slices.Contains(p.Newer, version):
		return ""
	case !sameModule(p.Version, version):
		return anotherModule
	default:
		return unlisted
	}
}

// sameModule reports whether two versions are of one Go module, so one path has both.
func sameModule(a, b string) bool {
	major := func(version string) string {
		switch at, _, _ := strings.Cut(version, "."); {
		case at == "v0", strings.HasSuffix(version, "+incompatible"):
			return "v1"
		default:
			return at
		}
	}

	return major(a) == major(b)
}

// errNotAsked is why the pins of a registry nobody asked were not looked up.
var errNotAsked = errors.New("it was not asked")

// kept returns the reason a policy that allows range keeps a version back.
func kept(versions string) string {
	return "the update policy allows only " + cmp.Or(versions, "patches")
}

// TagOf returns the tag of tags, a repository's by the commit each names, that says which
// release commit is: one with a whole version, as v4.3.1, rather than v4, which moves. It
// is empty when no tag names commit, or only one that says no whole version.
func TagOf(tags map[string]string, commit string) string {
	of := ""

	for tag, names := range tags {
		if names == commit && release.MatchString(tag) && (of == "" || tag < of) {
			of = tag
		}
	}

	return of
}
