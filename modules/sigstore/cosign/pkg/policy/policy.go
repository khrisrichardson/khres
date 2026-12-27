// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package policy reads who may sign each image, GitHub release asset and
// CodeRabbit release archive the workspace pins, from rules in the format of
// Talos's ImageVerificationConfig, and matches each pin to the rule that
// governs it, as a Talos node matches an image. A check that verifies each
// pin against that rule and the READMEs' pins tables that name its signer
// share one reading, so the two cannot disagree.
package policy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	pathpkg "path"
	"regexp"
	"slices"
	"strings"

	"github.com/distribution/reference"
	"github.com/ryanuber/go-glob"
	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	release "github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	coderabbit "github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
	oci "github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// dockerHub is Docker Hub's normalized domain.
const dockerHub = "docker.io"

// Rule is one rule of an ImageVerificationConfig.
type Rule struct {
	Image   string `yaml:"image"`
	Skip    bool   `yaml:"skip"`
	Deny    bool   `yaml:"deny"`
	Keyless *struct {
		Issuer       string `yaml:"issuer"`
		Subject      string `yaml:"subject"`
		SubjectRegex string `yaml:"subjectRegex"`
	} `yaml:"keyless"`
	PublicKey *struct {
		Certificate string `yaml:"certificate"`
	} `yaml:"publicKey"`
	// File and Line are where the rule is written: Read sets File, and Parse
	// sets Line.
	File string `yaml:"-"`
	Line int    `yaml:"-"`
}

// imageVerificationConfig is an ImageVerificationConfig document, whole, so
// that a key Talos does not define in one fails to parse.
type imageVerificationConfig struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Rules      []Rule `yaml:"rules"`
}

// Parse returns the image verification rules of contents, a policy file or a
// node's rendered configuration. A key an ImageVerificationConfig does not
// define is an error, so a misspelled one fails rather than leaving a rule
// weaker than written.
func Parse(contents string) ([]Rule, error) {
	var rules []Rule

	dec := yaml.NewDecoder(bytes.NewBufferString(contents))
	strict := yaml.NewDecoder(bytes.NewBufferString(contents))
	strict.KnownFields(true)

	for {
		var doc struct {
			Kind  string      `yaml:"kind"`
			Rules []yaml.Node `yaml:"rules"`
		}

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, err
		}

		// strict reads the same document as dec, so its error is this document's.
		var config imageVerificationConfig
		if err := strict.Decode(&config); err != nil && doc.Kind == Kind {
			return nil, err
		}

		if doc.Kind == Kind {
			for i := range doc.Rules {
				var r Rule
				if err := doc.Rules[i].Decode(&r); err != nil {
					return nil, err
				}

				r.Line = doc.Rules[i].Line
				rules = append(rules, r)
			}
		}
	}

	return rules, nil
}

// Match returns the first rule whose pattern matches image's registry and
// repository, as Talos matches them, with github.com/ryanuber/go-glob.
func Match(rules []Rule, image string) (Rule, bool) {
	repo := Repository(image)
	for _, r := range rules {
		if r.Image != "" && glob.Glob(normalizePattern(r.Image), repo) {
			return r, true
		}
	}

	return Rule{}, false
}

// Repository returns image's normalized registry and repository, without its
// tag or digest.
func Repository(image string) string {
	image, _, _ = strings.Cut(image, "@")
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		image = image[:i]
	}

	return normalizeRef(image)
}

// normalizeRef puts an image reference in the form Talos matches: an explicit
// registry, lower-cased, with Docker Hub as docker.io and its official images
// under library/. The pinned Talos release gets that form from imageref.Parse and
// RepositoryKey, in internal/pkg/containers/image/imageref/imageref.go: it
// parses with github.com/distribution/reference and folds the domain by hand, as
// normalizeDomain does. This keeps its own parse rather than that library's,
// which would change what it matches: the library rejects a malformed reference,
// and takes a first component that is not lower-case for a registry, which Talos
// then refuses, where this reads it as a Docker Hub namespace.
func normalizeRef(ref string) string {
	first, rest, ok := strings.Cut(ref, "/")
	if !ok || (!strings.ContainsAny(first, ".:") && first != "localhost") {
		first, rest = dockerHub, ref
	}

	first = normalizeDomain(first)
	if first == dockerHub && !strings.Contains(rest, "/") {
		rest = "library/" + rest
	}

	return pathpkg.Join(first, rest)
}

// normalizePattern normalizes a rule's pattern as Talos's imageref does: only
// the domain, up to any glob, so a pattern without a registry, such as
// library/nginx*, matches nothing. The pinned Talos release writes this by hand too, in
// NormalizePattern and normalizeDomainPattern of
// internal/pkg/containers/image/imageref/imageref.go; no library normalizes a
// glob.
func normalizePattern(pattern string) string {
	domain, repo, hasRepo := strings.Cut(pattern, "/")
	if i := strings.IndexRune(domain, '*'); i >= 0 {
		domain = normalizeDomain(domain[:i]) + domain[i:]
	} else {
		domain = normalizeDomain(domain)
	}

	if !hasRepo {
		return domain
	}

	return domain + "/" + repo
}

// normalizeDomain lower-cases a registry domain and folds Docker Hub's
// aliases into docker.io, as normalizeDomain does in the pinned Talos release's
// internal/pkg/containers/image/imageref/imageref.go. Talos writes it by hand on
// top of github.com/distribution/reference, which folds only index.docker.io,
// and go-containerregistry's name package would fold the other way, into
// index.docker.io.
func normalizeDomain(domain string) string {
	domain = strings.ToLower(domain)
	if domain == "index.docker.io" || domain == "registry-1.docker.io" {
		return dockerHub
	}

	return domain
}

// APIVersion and Kind are those of a Talos ImageVerificationConfig document,
// the format of every policy file Files finds.
const (
	APIVersion = "v1alpha1"
	Kind       = "ImageVerificationConfig"
)

// Files returns the files whose rules govern a pin, in path order: each
// hand-written YAML file of dir that holds an ImageVerificationConfig, found
// by its apiVersion and kind wherever the workspace keeps it, such as the
// rules for the workspace's pins and the policy its own Talos nodes enforce,
// so each governs the pins it names with no list to keep. A workspace that
// holds none has no rules.
func Files(ctx context.Context, dir *core.Directory) ([]string, error) {
	return FilesIn(ctx, treedirectory.Tree{Directory: dir})
}

// FilesIn returns the files of source whose rules govern a pin, as Files
// returns those of a directory.
func FilesIn(ctx context.Context, source tree.Tree) ([]string, error) {
	rules, err := attributes.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	matches, err := source.Search(ctx, `^kind: `+Kind+`$`, declaration.YAMLFiles)
	if err != nil {
		return nil, err
	}

	var files []string

	for _, m := range matches {
		if rules.Generated(m.File) || slices.Contains(files, m.File) {
			continue
		}

		contents, err := source.Contents(ctx, m.File)
		if err != nil {
			return nil, err
		}

		ok, err := Holds(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.File, err)
		}

		if ok {
			files = append(files, m.File)
		}
	}

	slices.Sort(files)

	return files, nil
}

// File returns the one file of dir Files finds, the workspace's policy, which
// cosign-transform/policy keeps to what it governs, or false when there is
// none. It fails when there are several, saying which, since by its kind
// alone no one of them is the workspace's.
func File(ctx context.Context, dir *core.Directory) (path string, found bool, err error) {
	files, err := Files(ctx, dir)
	if err != nil {
		return "", false, err
	}

	switch len(files) {
	case 0:
		return "", false, nil
	case 1:
		return files[0], true, nil
	default:
		return "", false, fmt.Errorf("several files hold an %s, %s, where one may: "+
			"by its kind alone, none of them is the workspace's policy",
			Kind, strings.Join(files, ", "))
	}
}

// Holds reports whether contents, a YAML file, holds a document whose
// apiVersion and kind are those of an ImageVerificationConfig.
func Holds(contents string) (bool, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))

	for {
		var doc struct {
			APIVersion string `yaml:"apiVersion"`
			Kind       string `yaml:"kind"`
		}

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		if doc.APIVersion == APIVersion && doc.Kind == Kind {
			return true, nil
		}
	}
}

// WellFormed fails unless image is an image reference as the distribution
// grammar writes one, which is what Talos and the registries take. Match reads
// any other by a guess, so nothing it says of one can be relied on.
func WellFormed(image string) error {
	if _, err := reference.ParseNormalizedNamed(image); err != nil {
		return fmt.Errorf("%q is no image reference: %w", image, err)
	}

	return nil
}

// ImageRefs returns, for each image pins pin, the references by digest it is
// pinned to, and none for one pinned by no digest. It fails on each pin whose
// image is not WellFormed, naming its line.
func ImageRefs(pins []marker.Pin) (map[string][]string, error) {
	var errs []error

	refs := map[string][]string{}

	for i := range pins {
		image, ok := pins[i].Repository()
		if !ok {
			continue
		}

		_, fixed := pins[i].Image()

		ref := image
		if fixed {
			ref += ":" + pins[i].Value()
		}

		if err := WellFormed(ref); err != nil {
			errs = append(errs, fmt.Errorf("%s: line %d: %w", pins[i].File, pins[i].Line, err))

			continue
		}

		if _, ok := refs[image]; !ok {
			refs[image] = nil
		}

		if fixed && !slices.Contains(refs[image], ref) {
			refs[image] = append(refs[image], ref)
		}
	}

	return refs, errors.Join(errs...)
}

// Image returns the image p pins, and the reference by digest it is pinned
// to, or "" when it is pinned by no digest: a pin whose setter names a
// registry the image transformer reads, or one whose template writes an image
// reference around its setters, such as
// registry.k8s.io/kube-apiserver:${https://github.com/kubernetes/kubernetes.git},
// whose setters name something else. It returns false for any other pin.
func Image(p *khrespins.Pin) (image, ref string, ok bool) {
	host, _, _ := strings.Cut(p.Setter, "/")
	if slices.Contains(oci.Hosts, host) {
		image, ref = oci.PinnedRef(p.Setter, p.Pinned())

		return image, ref, true
	}

	image, ok = embeddedImage(p)
	if !ok {
		return "", "", false
	}

	if strings.Contains(p.Value, "@sha256:") {
		ref = strings.TrimPrefix(p.Value, imageScheme)
	}

	return image, ref, true
}

// Read returns the rules of files, in order, each read with read, without those
// that name no image, as NamesNone says. A node's policy may end with one that
// denies every other image, or skip every image to leave that node unverified,
// and neither says who signs a pin: verifying one already fails when no rule
// names it, saying which file to name it in.
func Read(files []string, read func(file string) (string, error)) ([]Rule, error) {
	var rules []Rule

	for _, file := range files {
		contents, err := read(file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		found, err := Parse(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if len(found) == 0 {
			return nil, errors.New(file + " has no ImageVerificationConfig rules")
		}

		for i := range found {
			found[i].File = file
		}

		rules = append(rules, slices.DeleteFunc(found, NamesNone)...)
	}

	return rules, nil
}

// NamesNone reports whether r names no image and no signer: it denies or skips
// every image.
func NamesNone(r Rule) bool {
	return (r.Deny || r.Skip) && r.Image != "" && strings.Trim(r.Image, "*/") == ""
}

// imageScheme is the scheme Dagger names an engine image with, as in
// image://registry.dagger.io/engine:v1.
const imageScheme = "image://"

// embeddedImage returns the image a pin's whole value names, without its tag
// or digest, when its template writes an image reference around its setters:
// one that starts with a registry, a host with a dot or a port, then a path,
// before its first setter, as
// registry.k8s.io/kube-apiserver:${https://github.com/kubernetes/kubernetes.git}
// or image://registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest} do.
func embeddedImage(p *khrespins.Pin) (string, bool) {
	prefix, _, ok := strings.Cut(strings.TrimPrefix(p.Template, imageScheme), "${")
	if !ok || strings.Contains(prefix, "://") {
		return "", false
	}

	host, path, ok := strings.Cut(prefix, "/")
	if !ok || path == "" || !strings.ContainsAny(host, ".:") {
		return "", false
	}

	return Repository(strings.TrimPrefix(p.Value, imageScheme)), true
}

// ReleaseAssets returns every GitHub release asset pins pin, each once, by the
// name it has at its version. It fails on one that no sha256 fixes, and on a file
// outside GitHub that none does, which Archives would leave out.
func ReleaseAssets(pins []marker.Pin) ([]release.Asset, error) {
	var (
		assets []release.Asset
		errs   []error
	)

	for i := range pins {
		p := &pins[i]
		if p.MutableFile() {
			errs = append(errs, fmt.Errorf("%s: line %d: %s is pinned at %s by no sha256, so the pin is "+
				"not immutable", p.File, p.Line, p.Written, p.Version))

			continue
		}

		repository, name, ok := p.ReleaseFile()
		if !ok {
			continue
		}

		a, err := release.AssetOf(repository, name, p.Version, p.Algorithm+":"+p.Digest)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: line %d: %w", p.File, p.Line, err))

			continue
		}

		if !slices.Contains(assets, a) {
			assets = append(assets, a)
		}
	}

	return assets, errors.Join(errs...)
}

// Archives returns what a rule governs for the release archives pinned outside
// GitHub by pins, each once: CodeRabbit's release directory,
// cli.coderabbit.ai/releases, when one of its archives is pinned. Such a host
// publishes no Sigstore bundle beside an archive, so the rule that governs it
// can only skip it.
func Archives(pins []marker.Pin) []string {
	var sources []string

	for i := range pins {
		address, _ := pins[i].Archive()
		if source, ok := ArchiveSource(address); ok && !slices.Contains(sources, source) {
			sources = append(sources, source)
		}
	}

	return sources
}

// ArchiveSource returns CodeRabbit's release directory, without its scheme, for
// the address of one of its archives in the newest release, as
// https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip is, and
// false for any other address.
func ArchiveSource(address string) (string, bool) {
	if _, err := coderabbit.ParseURL(address); err != nil {
		return "", false
	}

	return strings.TrimPrefix(coderabbit.Releases, "https://"), true
}

// Signer says, in a few words, who r holds a pin's signature to, as a pins
// table shows it beside a link to r: a GitHub Actions workflow's repository and
// file, the issuer of any other keyless identity, a public key, or that the pin
// is unsigned and its digest alone fixes it.
func Signer(r Rule) string {
	switch {
	case r.Skip:
		return "unsigned: its digest alone"
	case r.Deny:
		return "denied"
	case r.PublicKey != nil:
		return "a public key"
	case r.Keyless != nil:
		identity := r.Keyless.Subject
		if identity == "" {
			identity = unescape(strings.TrimPrefix(r.Keyless.SubjectRegex, "^"))
		}

		if m := workflow.FindStringSubmatch(identity); m != nil {
			return "keyless, by `" + m[1] + "`'s `" + m[2] + "`"
		}

		issuer := strings.TrimPrefix(r.Keyless.Issuer, "https://")

		return "keyless, by an `" + issuer + "` identity"
	}

	return "no signer"
}

// workflow matches a GitHub Actions workflow identity: its repository and
// workflow file.
var workflow = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/\.github/workflows/([^@]+)@`)

// unescape returns a regular expression's literal text, without the
// backslashes that escape its metacharacters.
func unescape(expr string) string {
	var b strings.Builder

	for i := 0; i < len(expr); i++ {
		if expr[i] == '\\' && i+1 < len(expr) {
			i++
		}

		b.WriteByte(expr[i])
	}

	return b.String()
}

// Source returns what a rule governs for the values setter writes: the image
// a setter of the image transformer names, or the repository of the GitHub
// release asset a setter of the release transformer names, or CodeRabbit's
// release directory for one of its archives, with or without a suffix. It
// returns false for any other setter.
func Source(setter string) (string, bool) {
	host, _, _ := strings.Cut(setter, "/")
	if slices.Contains(oci.Hosts, host) {
		image, _ := oci.SplitSetter(setter)

		return image, true
	}

	bare := setter
	for _, suffix := range slices.Concat(coderabbit.TagSuffixes, coderabbit.ContentSuffixes) {
		if b, ok := strings.CutSuffix(setter, suffix); ok {
			bare = b

			break
		}
	}

	if source, ok := ArchiveSource(bare); ok {
		return source, true
	}

	rawURL, _ := release.SplitSetter(setter)

	owner, repo, _, err := release.ParseURL(rawURL)
	if err != nil {
		return "", false
	}

	return release.ReleaseHost + "/" + owner + "/" + repo, true
}
