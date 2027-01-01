// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package marker reads the pins of a file by their marker: a string value with
// a comment on its line that names the value's package by its Package URL
// (purl, ECMA-427), without a version. In YAML the value is a scalar:
//
//	PRETTIER: 3.10.3 # pin: pkg:npm/prettier
//
// and in Go a string literal:
//
//	const goVersion = "1.27.5" // pin: pkg:golang/go
//
// and in TOML a string of one line, as the source of a module in dagger.toml:
//
//	source = "github.com/o/r/dir@<commit>" # pin: pkg:github/o/r
//
// and in a shell script what a variable or an element of an array is assigned, also as the
// default of an expansion:
//
//	VERSION=${VERSION:-1.2.3} # pin: pkg:npm/tool
//
// and in HCL, as Terraform reads it, a string that an attribute is given:
//
//	version = "1.2.3" # pin: pkg:npm/tool
//
// A Dockerfile has no comment at the end of a line, so there the marker stands on the line
// above, of an image that a FROM or a COPY names or of the value of an ARG or an ENV:
//
//	# pin: pkg:oci/tool?repository_url=ghcr.io/o/tool
//	FROM ghcr.io/o/tool:1.2.3@sha256:<digest>
//
// So it does in a unit of systemd, a Quadlet of Podman's among them, above a setting:
//
//	# pin: pkg:oci/tool?repository_url=ghcr.io/o/tool
//	Image=ghcr.io/o/tool:1.2.3@sha256:<digest>
//
// A commit is that of a release, whose tag names it. One of a branch has the branch
// where a purl has a version, since the value has no place for it:
//
//	source = "github.com/o/r/dir@<commit>" # pin: pkg:github/o/r@main
//
// The value is the version alone, or the version with what fixes its content:
// version@sha256:digest for a file or an image, version@sha1:commit for a Git
// tag. Where another tool reads the value, it may start with a name, which must
// be the one the purl has: repository:tag@sha256:digest for an image, and
// owner/repository/path@commit for a GitHub Action, or github.com/owner/repository/path@commit
// for a Dagger module, whose version is its commit, and package=version for an APK, as apko
// lists one.
// A marker that cannot be read, or that stands beside no value or several,
// is an error, never skipped, since a pin nobody reads goes stale unseen. A comment
// of any but YAML alone on its line that says something before the marker, as the
// examples above do, is text. Write moves a pin where it stands.
package marker

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// Key is the key of a pin's comment: the pin of # pin: <purl>.
const Key setters.Marker = "pin"

// Pin is one marked value.
type Pin struct {
	// File is the file that holds the value, and Line its line, from 1.
	File string
	Line int
	// Symbol names the value in File: the path of a YAML value's keys, as
	// spec.version, that of a TOML one's, or the name of the Go declaration and field it is
	// given to.
	Symbol string
	// Written is the purl as the marker writes it, and Purl its canonical
	// form, which two markers of one package share.
	Written, Purl string
	// Version is the version the value pins, and Algorithm and Digest what
	// fixes its content: sha256, or sha1 for a commit. Both are empty when
	// the value is a version alone. The version of a GitHub Action or a Dagger module is its
	// commit.
	Version, Algorithm, Digest string
	// Path is where the GitHub Action or the Dagger module pinned is in its repository, and
	// empty for one at its root and for any other pin.
	Path string
	// Branch is true of a commit whose marker names the branch it is of, which is Version.
	Branch bool
}

// Value returns the version with what fixes its content, as version@sha256:digest,
// the version alone when nothing does, and the commit of a GitHub Action or a Dagger module.
func (p *Pin) Value() string {
	if p.Digest == "" || p.Digest == p.Version {
		return p.Version
	}

	return p.Version + "@" + p.Algorithm + ":" + p.Digest
}

// TagCommit returns the commit a Git tag or branch is pinned at, as a tool
// built from source is, and false for any other pin. A GitHub Action's or a Dagger
// module's has one only when its marker names its branch.
func (p *Pin) TagCommit() (string, bool) {
	if p.Algorithm != sha1 || p.Digest == p.Version {
		return "", false
	}

	return p.Digest, true
}

// CommitAlone returns the address of the GitHub repository whose commit is pinned with no
// version beside it, as a GitHub Action's and a Dagger module's are, and false for any other
// pin, one of another registry too.
func (p *Pin) CommitAlone() (address string, ok bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || of.Type != packageurl.TypeGithub || p.Digest == "" || p.Digest != p.Version {
		return "", false
	}

	if _, elsewhere := OtherRegistry(p.Purl); elsewhere {
		return "", false
	}

	return "https://github.com/" + of.Namespace + "/" + of.Name, true
}

// inGit starts the address of a Git repository in a purl's vcs_url, as SPDX writes it.
const inGit = "git+"

// GitRepository returns the address of the Git repository p pins a tag, a branch or a
// commit of: that of pkg:github/o/r or pkg:bitbucket/o/r, and on any other host the
// vcs_url of a pkg:generic, as pkg:generic/r?vcs_url=git+https://git.example/o/r. It is
// false for a pin of anything else, as a file of a release, and for an address that is not
// read by https.
func (p *Pin) GitRepository() (address string, ok bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil {
		return "", false
	}

	qualifiers := of.Qualifiers.Map()
	repository := of.Namespace + "/" + of.Name

	switch of.Type {
	case packageurl.TypeGithub:
		return "https://github.com/" + repository, len(qualifiers) == 0
	case packageurl.TypeBitbucket:
		return "https://bitbucket.org/" + repository, len(qualifiers) == 0
	case packageurl.TypeGeneric:
		address, ok = strings.CutPrefix(qualifiers[vcsURL], inGit)

		return address, ok && len(qualifiers) == 1 && strings.HasPrefix(address, "https://")
	default:
		return "", false
	}
}

// Of returns the name of the package pinned, when its purl is of kind, a purl's
// type, and namespace, as git for pkg:apk/wolfi/git of apk and wolfi, and false
// for any other pin, one of another registry too.
func (p *Pin) Of(kind, namespace string) (name string, ok bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || of.Type != kind || of.Namespace != namespace {
		return "", false
	}

	if _, elsewhere := OtherRegistry(p.Purl); elsewhere {
		return "", false
	}

	return of.Name, true
}

// elsewhere are the hosts of the public registry that a type of purl has, of a type whose
// packages are looked up by other means than those of a registry.Public.
var elsewhere = map[string][]string{
	packageurl.TypeGithub: {"github.com"},
	packageurl.TypeGolang: {hosts.GoProxy},
}

// PublicHosts returns the hosts of the public registry of the type of purl, or none when it
// has no such registry.
func PublicHosts(purl string) []string {
	of, err := packageurl.FromString(purl)
	if err != nil {
		return nil
	}

	return slices.Clone(publicOf(&of))
}

// OtherRegistry returns the repository_url of purl, or else its download_url, and true, when
// that is no address of the public registry of its type. The public one may have a package of
// that name too, which is another's. An image's purl always names its registry, and a generic
// one's download_url is its only source, so neither is of another. A vcs_url says where the
// source of a package is, which may be anywhere, and nothing of its registry.
func OtherRegistry(purl string) (address string, ok bool) {
	of, err := packageurl.FromString(purl)
	if err != nil || of.Type == packageurl.TypeOCI {
		return "", false
	}

	public := publicOf(&of)
	qualifiers := of.Qualifiers.Map()

	if address = qualifiers[repositoryURL]; address != "" && !onHost(address, public) {
		return address, true
	}

	address = qualifiers[downloadURL]
	if address == "" || of.Type == packageurl.TypeGeneric || onHost(address, public) {
		return "", false
	}

	return address, true
}

// publicOf returns the hosts of the public registry of the type and the namespace of a purl.
func publicOf(of *packageurl.PackageURL) []string {
	if public, ok := registry.For(of.Type, of.Namespace); ok {
		return public.Hosts
	}

	return elsewhere[of.Type]
}

// Public returns purl, or that of the package of the same name of the public registry of its
// type, when mirrored says that its repository_url is a mirror of that registry, whose hosts
// it is given. A download_url stays, since it names one file.
func Public(purl string, mirrored func(address string, public []string) bool) string {
	of, err := packageurl.FromString(purl)
	if err != nil {
		return purl
	}

	qualifiers := of.Qualifiers.Map()

	address, public := qualifiers[repositoryURL], publicOf(&of)
	if address == "" || !mirrored(address, public) {
		return purl
	}

	delete(qualifiers, repositoryURL)
	of.Qualifiers = packageurl.QualifiersFromMap(qualifiers)

	return of.ToString()
}

// onHost reports whether address, with or without its scheme, is on one of hosts.
func onHost(address string, among []string) bool {
	if _, after, found := strings.Cut(address, "://"); found {
		address = after
	}

	host, _, _ := strings.Cut(address, "/")

	return slices.Contains(among, strings.ToLower(host))
}

// Npm returns the name of the npm package pinned, with its scope, as @dprint/toml, and
// false for any other pin, one of another registry too.
func (p *Pin) Npm() (name string, ok bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || of.Type != packageurl.TypeNPM {
		return "", false
	}

	if _, elsewhere := OtherRegistry(p.Purl); elsewhere {
		return "", false
	}

	return path.Join(of.Namespace, of.Name), true
}

// NpmRegistry returns the address of the registry that the npm package pinned is of, npm's own
// unless its purl's repository_url names another, and false for any other pin and for one
// that is downloaded from elsewhere.
func (p *Pin) NpmRegistry() (address string, ok bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || of.Type != packageurl.TypeNPM {
		return "", false
	}

	address, elsewhere := OtherRegistry(p.Purl)
	qualifiers := of.Qualifiers.Map()

	switch {
	case !elsewhere:
		return "https://" + publicOf(&of)[0], true
	case qualifiers[downloadURL] != "" || address != qualifiers[repositoryURL]:
		return "", false
	case !strings.Contains(address, "://"):
		// A purl may leave out the scheme.
		return "https://" + address, true
	}

	return address, true
}

// Repository returns the repository of the image pinned, as registry/repository,
// whether or not a digest fixes it, and false for any other pin.
func (p *Pin) Repository() (string, bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || of.Type != packageurl.TypeOCI {
		return "", false
	}

	repository := of.Qualifiers.Map()[repositoryURL]

	return repository, repository != ""
}

// Image returns the repository of the image a tag and a digest pin, as
// registry/repository, and false for any other pin.
func (p *Pin) Image() (string, bool) {
	repository, ok := p.Repository()
	if !ok || p.Algorithm != sha256 {
		return "", false
	}

	return repository, true
}

// MutableFile reports whether the pin is of a file of a GitHub release, or of a
// file outside GitHub, that no digest fixes, so what it downloads may change.
func (p *Pin) MutableFile() bool {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || p.Algorithm == sha256 {
		return false
	}

	qualifiers := of.Qualifiers.Map()

	return qualifiers[fileName] != "" || qualifiers[downloadURL] != ""
}

// ReleaseFile returns the file of a GitHub release that a tag and a digest pin: its
// repository, as owner/name, and its name, and false for any other pin.
func (p *Pin) ReleaseFile() (repository, name string, ok bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || of.Type != packageurl.TypeGithub || p.Algorithm != sha256 {
		return "", "", false
	}

	pattern := of.Qualifiers.Map()[fileName]

	return of.Namespace + "/" + of.Name, FileName(pattern, p.Version), pattern != ""
}

// Archive returns the address of the file outside GitHub that a version and a digest
// pin, its purl's download_url, and false for any other pin. It is that of the
// newest release's file, as https://example.com/latest/x.zip, whatever the
// version.
func (p *Pin) Archive() (address string, ok bool) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil || of.Type != packageurl.TypeGeneric || p.Algorithm != sha256 {
		return "", false
	}

	address = of.Qualifiers.Map()[downloadURL]

	return address, address != ""
}

// Named returns the pin's purl with the name its file has at its version, where
// the marker writes a pattern, as shellcheck-v0.12.0.zip for shellcheck-*.zip,
// and the purl itself for any other pin.
func (p *Pin) Named() string {
	of, err := packageurl.FromString(p.Purl)
	if err != nil {
		return p.Purl
	}

	qualifiers := of.Qualifiers.Map()

	pattern, ok := qualifiers[fileName]
	if !ok {
		return p.Purl
	}

	qualifiers[fileName] = FileName(pattern, p.Version)
	of.Qualifiers = packageurl.QualifiersFromMap(qualifiers)

	return of.ToString()
}

// fileName is the purl qualifier that names a file of a release.
const fileName = "file_name"

// repositoryURL is the purl qualifier that names a package's registry.
const repositoryURL = "repository_url"

// vcsURL is the purl qualifier that says where a package's source is.
const vcsURL = "vcs_url"

// downloadURL is the qualifier that names where a package or a file is downloaded from.
const downloadURL = "download_url"

// afterV finds the * of a file name that has the v of a version before it.
var afterV = regexp.MustCompile(`(^|[^A-Za-z0-9])v\*`)

// FileName returns the name of the file that pattern, a purl's file_name, matches
// in the release version: its * is the version, without the v the pattern
// already has.
func FileName(pattern, version string) string {
	if afterV.MatchString(pattern) {
		version = strings.TrimPrefix(version, "v")
	}

	return strings.ReplaceAll(pattern, "*", version)
}

// The algorithms a value may fix its content by.
const (
	sha1   = "sha1"
	sha256 = "sha256"
)

// digests match what a value may fix its content by, for each algorithm.
var digests = map[string]*regexp.Regexp{
	sha1:   regexp.MustCompile(`^[0-9a-f]{40}$`),
	sha256: regexp.MustCompile(`^[0-9a-f]{64}$`),
}

// bare matches a digest or a commit with no version before it.
var bare = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

// versioned are the qualifiers that say which version a purl is of, or what
// its content is, which the value beside a marker says.
var versioned = []string{"checksum", "tag", "vers"}

// breaks finds what ends a line in YAML and not in an editor: a carriage return
// alone, which Go drops from a comment, and Unicode's next line, line separator
// and paragraph separator.
var breaks = regexp.MustCompile(`\r(?:[^\n]|$)|[\x{85}\x{2028}\x{2029}]`)

// errBreaks is why a file with one of breaks is refused.
var errBreaks = errors.New("a line ends in a character other than a newline, so no line number " +
	"would name a pin's line")

// Read returns the pins of file, whose text is contents, in the order it holds
// them. A file that is neither YAML, Go, TOML, HCL, a shell script, a Dockerfile nor a
// unit of systemd, by its name, has none.
func Read(file, contents string) ([]Pin, error) {
	found, err := readHeld(file, contents)
	if err != nil {
		return nil, err
	}

	return pinsOf(found), nil
}

// held is a pin with the string that holds it, and where that stands.
type held struct {
	Pin

	// value is the whole string, which may start with a name.
	value string
	// token is where the string's token stands, and its text, as Old.
	token inplace.Replacement
	// written returns the token of another string, in the style of this one,
	// and false when the string does not fit on its line.
	written func(value string) (string, bool)
}

// pinsOf returns the pins of found, or nil when there are none.
func pinsOf(found []held) []Pin {
	if len(found) == 0 {
		return nil
	}

	pins := make([]Pin, 0, len(found))
	for i := range found {
		pins = append(pins, found[i].Pin)
	}

	return pins
}

// readHeld reads what Read does, each pin with the string that holds it.
func readHeld(file, contents string) ([]held, error) {
	of, ok := formatOf(file)
	if !ok || !strings.Contains(contents, Key.Search()) {
		return nil, nil
	}

	if breaks.MatchString(contents) {
		return nil, fmt.Errorf("%s: %w", file, errBreaks)
	}

	found, err := of.pins(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	for i := range found {
		found[i].File = file
	}

	return found, nil
}

// pinOf returns the pin that comment, the comment of a line in YAML's form,
// makes of value, and false when the comment holds no marker.
func pinOf(comment, value string) (pin Pin, ok bool, err error) {
	marked := Key.Marked(comment)
	if len(marked) == 0 {
		return Pin{}, false, nil
	}

	if hasLogin := withoutLogin(comment); hasLogin != nil {
		return Pin{}, false, hasLogin
	}

	written, ok := Key.Template(comment)
	if !ok {
		return Pin{}, false, fmt.Errorf("%q is not one marker: want %s", comment,
			Key.Comment("<purl>"))
	}

	p, err := parsePackage(written)
	if err != nil {
		return Pin{}, false, err
	}

	branch := p.Version
	p.Version = ""
	pin = Pin{Written: written, Purl: p.ToString()}

	switch p.Type {
	case packageurl.TypeGithub:
		var isAction bool

		pin.Path, pin.Digest, isAction, err = sourceCommit(p.Namespace+"/"+p.Name, value)
		if err == nil && isAction {
			pin.Version, pin.Algorithm = pin.Digest, sha1
			err = pin.onBranch(branch)
		}

		if err != nil || isAction {
			return pin, true, err
		}
	case packageurl.TypeOCI:
		if value, err = imageVersion(p.Qualifiers.Map()[repositoryURL], value); err != nil {
			return Pin{}, false, err
		}
	case packageurl.TypeApk:
		if value, err = apkVersion(p.Name, value); err != nil {
			return Pin{}, false, err
		}
	}

	if branch != "" {
		return Pin{}, false, errVersioned(written, branch)
	}

	pin.Version, pin.Algorithm, pin.Digest, err = split(value)

	return pin, true, err
}

// release matches a version that a tag names, or a commit, neither of which is a branch.
var release = regexp.MustCompile(`^(?:v?\d+\.\d+\.\d+.*|[0-9a-f]{40})$`)

// onBranch makes p, a commit alone, one of branch, what its marker has where a purl has a
// version, and leaves it as it is when that is empty.
func (p *Pin) onBranch(branch string) error {
	if release.MatchString(branch) {
		return fmt.Errorf("%q names %s, which is no branch: leave out a release's version, since "+
			"the tag that names the commit says it", p.Written, branch)
	}

	if branch != "" {
		p.Version, p.Branch = branch, true
	}

	return nil
}

// errVersioned returns why written, a purl of version, is no marker of a value that holds
// a version itself.
func errVersioned(written, version string) error {
	return fmt.Errorf("%q names version %q, which its value says", written, version)
}

// onGitHub starts the source of a Dagger module in a GitHub repository.
const onGitHub = "github.com/"

// sourceCommit returns the commit of value and the path in repository that it uses: a
// GitHub Action as a workflow uses it, owner/repository/path@commit, or a Dagger module as
// dagger.toml does, with github.com/ before that. It returns false when value is a version,
// which may hold a slash too, as kustomize/v5.0.0@sha1:commit does. It fails for a source in
// another repository than repository, and for one at a tag or a short commit, which do not
// fix its content.
func sourceCommit(repository, value string) (within, commit string, ok bool, err error) {
	name, commit, isAt := strings.Cut(value, "@")

	// An address with a // in it, as a Kustomize remote's, names no source of its own.
	if !strings.Contains(name, "//") {
		name = strings.TrimPrefix(name, onGitHub)
	}

	isWithin := strings.HasPrefix(strings.ToLower(name)+"/", strings.ToLower(repository)+"/")

	switch {
	case !isWithin && (!isAt || strings.Contains(commit, ":")):
		return "", "", false, nil
	case !isWithin:
		return "", "", false, fmt.Errorf("%q is not of %s, which its purl names", value, repository)
	case !digests[sha1].MatchString(commit):
		return "", "", false, fmt.Errorf("%q does not end in @ and a full commit, which a tag or "+
			"a short one may not stay: write %s@ and the 40 digits of the commit it is now", value,
			strings.TrimSuffix(value, "@"+commit))
	}

	return strings.Trim(name[len(repository):], "/"), commit, true, nil
}

// imageVersion returns value without the repository an image reference starts
// with, repository:tag@digest, and value itself when it is a version alone.
// It fails for an image of another repository than repository.
func imageVersion(repository, value string) (string, error) {
	name, _, _ := strings.Cut(value, "@")
	if !strings.ContainsAny(name, ":/") {
		return value, nil
	}

	if repository == "" {
		return "", fmt.Errorf("%q names a repository and its purl none: give the purl repository_url, "+
			"as ?repository_url=docker.io/library/nginx, or write the tag alone", value)
	}

	version, ok := strings.CutPrefix(value, repository+":")
	if tag, _, _ := strings.Cut(version, "@"); !ok || strings.Contains(tag, "/") {
		// The tag is what follows the last colon, unless that one starts a registry's port.
		tag = name[strings.LastIndex(name, ":")+1:]
		if tag == "" || strings.Contains(tag, "/") {
			tag = "<tag>"
		}

		return "", fmt.Errorf("%q is not a tag of the repository its purl names: write %s:%s, or name "+
			"the other repository in the purl", value, repository, tag+value[len(name):])
	}

	return version, nil
}

// apkVersion returns value without the package it may start with, package=version, and value
// itself when it is a version alone. It fails for another package than name, and for what
// pins no version of it: the package alone, and a range, as package~version.
func apkVersion(name, value string) (string, error) {
	if !strings.ContainsAny(value, "=~<>") && value != name {
		return value, nil
	}

	version, ok := strings.CutPrefix(value, name+"=")
	if !ok || strings.ContainsAny(version, "=~<>") {
		return "", fmt.Errorf("%q does not pin a version of %s: write %s=version, or the version alone",
			value, name, name)
	}

	return version, nil
}

// Canonical returns the canonical form of written, a purl whose separators may
// be escaped or not, which names a package of a type the specification has and
// no version of it.
func Canonical(written string) (string, error) {
	p, err := parse(written)
	if err != nil {
		return "", err
	}

	return p.ToString(), nil
}

// Readable returns written, a purl Canonical reads, as readable as purl allows:
// with escapes only where it would not read the same without them.
func Readable(written string) (string, error) {
	canonical, err := Canonical(written)
	if err != nil {
		return "", err
	}

	readable, err := url.PathUnescape(canonical)
	if err != nil {
		return canonical, nil //nolint:nilerr // the escaped form is as right
	}

	if again, err := Canonical(readable); err != nil || again != canonical ||
		strings.ContainsAny(readable, " \t") {
		return canonical, nil //nolint:nilerr // the readable form is another purl
	}

	return readable, nil
}

// parse reads written as Canonical does.
func parse(written string) (packageurl.PackageURL, error) {
	p, err := parsePackage(written)
	if err == nil && p.Version != "" {
		err = errVersioned(written, p.Version)
	}

	return p, err
}

// parsePackage reads written as parse does, with the version it may name.
func parsePackage(written string) (packageurl.PackageURL, error) {
	if err := withoutLogin(written); err != nil {
		return packageurl.PackageURL{}, err
	}

	p, err := packageurl.FromString(written)
	if err != nil {
		return p, fmt.Errorf("%q: %w", written, err)
	}

	if _, known := packageurl.KnownTypes[p.Type]; !known && !registry.Has(p.Type) {
		return p, fmt.Errorf("%q: purl has no type %q, and no package registers one", written, p.Type)
	}

	if of, ok := registry.For(p.Type, p.Namespace); ok && of.Form != nil {
		if name := of.Form(p.Name); name != p.Name {
			return p, fmt.Errorf("%q: that package is %s, as what is known of it says: write that",
				written, name)
		}
	}

	qualifiers := p.Qualifiers.Map()
	for _, key := range versioned {
		if _, ok := qualifiers[key]; ok {
			return p, fmt.Errorf("%q has the qualifier %s, which its value says", written, key)
		}
	}

	return p, nil
}

// login matches an address with a login before its host: anything there in one of http or
// https, whose user may be a token, and a password in any other, since a user alone is
// part of an SSH address. An image's address has no scheme, and no user. A password may hold
// a character that would end the host, as a slash, so what follows a first colon and is no
// port is one up to any later @, unless the colon is of an IPv6 address. One that starts as a
// port does, or a token with a slash, leaves a host with no dot in front, and has the real host
// after its @, which a scope or a version there is not.
var login = regexp.MustCompile(`(?i)https?://[^/?#\s]*@|://[^/?#\s:@]*:[^/?#\s@]*@|` +
	`repository_url=[^/?#&\s]*@|` +
	`(?:://|repository_url=)[^/?#&\s:@[]*:[0-9]*[^0-9/?#&\s]\S*@|` +
	`(?:://|repository_url=)[^/?#&\s:@.[]+(?::[0-9]*)?[/?#][^&\s]*[^/&\s]@` +
	`(?:[a-z0-9-]+\.)+[a-z][a-z0-9-]*(?::[0-9]+)?(?:[/?#&\s]|$)`)

// escaped matches a character of a purl that is written by its code, as %40 is.
var escaped = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

// errLogin is why a marker with a login is refused. It leaves the marker out, since what
// says it may be public.
var errLogin = errors.New("a pin's marker has an address with a login in it, which would go " +
	"wherever the pin is named: leave it out, and change it if it is a real one")

// withoutLogin returns errLogin when text, a purl or the comment with one, has an address
// with a login, however many times it is escaped.
func withoutLogin(text string) error {
	for {
		if login.MatchString(text) {
			return errLogin
		}

		if !escaped.MatchString(text) {
			return nil
		}

		text = escaped.ReplaceAllStringFunc(text, func(code string) string {
			plain, err := url.PathUnescape(code)
			if err != nil {
				return ""
			}

			return plain
		})
	}
}

// split returns the version value pins and what fixes its content, if
// anything does.
func split(value string) (version, algorithm, digest string, err error) {
	version, fixed, isFixed := strings.Cut(value, "@")

	if version == "" || strings.ContainsAny(version, ": \t\n") {
		return "", "", "", fmt.Errorf("%q does not start with a version", value)
	}

	if bare.MatchString(version) {
		return "", "", "", fmt.Errorf("%q is a digest or a commit and no version: write "+
			"version@sha256:digest or version@sha1:commit", version)
	}

	if !isFixed {
		return version, "", "", nil
	}

	algorithm, digest, _ = strings.Cut(fixed, ":")

	if want, ok := digests[algorithm]; !ok || !want.MatchString(digest) {
		return "", "", "", fmt.Errorf("%q does not fix its version by a sha1 or sha256 in lower-case "+
			"hex", value)
	}

	return version, algorithm, digest, nil
}

// errBeside is why a marker that stands beside no one value is refused.
var errBeside = errors.New("a pin's marker stands beside no string value of its own: write it at " +
	"the end of the line of the one value it pins")

// at returns err with the line it is of.
func at(line int, err error) error {
	return fmt.Errorf("line %d: %w", line, err)
}
