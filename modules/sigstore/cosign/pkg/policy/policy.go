// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package policy reads who may sign each image, GitHub release asset and
// other file the workspace pins, from rules in the format of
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
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/distribution/reference"
	"github.com/ryanuber/go-glob"
	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
	coderabbit "github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/pkg/archive"
	oci "github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/image"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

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
// weaker than written. They are nil when no ImageVerificationConfig in contents
// has a list of rules, and empty when one has a list that holds none.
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
			return nil, fmt.Errorf("read the YAML: %w", err)
		}

		// strict reads the same document as dec, so its error is this document's.
		var config imageVerificationConfig
		if err := strict.Decode(&config); err != nil && doc.Kind == Kind {
			return nil, fmt.Errorf("read the policy: %w", err)
		}

		if doc.Kind == Kind && doc.Rules != nil {
			if rules == nil {
				rules = []Rule{}
			}

			for i := range doc.Rules {
				var r Rule
				if err := doc.Rules[i].Decode(&r); err != nil {
					return nil, fmt.Errorf("read rule %d: %w", i+1, err)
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

// Governors returns the rules that govern image, of rules that Read read of several files: the
// first of each file that matches it, as Match finds it. What one file asks of an image no other
// waives, so one that skips it is left out when another's doesn't, and each that is left must
// hold: which file is read first decides nothing.
func Governors(rules []Rule, image string) []Rule {
	var governing []Rule

	files := map[string][]Rule{}

	for _, r := range rules {
		files[r.File] = append(files[r.File], r)
	}

	for _, file := range slices.Sorted(maps.Keys(files)) {
		if r, ok := Match(files[file], image); ok {
			governing = append(governing, r)
		}
	}

	skips := func(r Rule) bool { return r.Skip }
	if slices.ContainsFunc(governing, func(r Rule) bool { return !r.Skip }) {
		governing = slices.DeleteFunc(governing, skips)
	}

	return governing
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
// so each governs the pins it names with no list to keep. One below examples or
// testdata shows a policy or tests one, and governs nothing. A workspace that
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

	// Any line that may be the kind's: Holds reads the file as YAML.
	matches, err := source.Search(ctx, `kind.*`+Kind, declaration.YAMLFiles)
	if err != nil {
		return nil, err
	}

	var files []string

	for _, m := range matches {
		if rules.Generated(m.File) || shown(m.File) || slices.Contains(files, m.File) {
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

// shown reports whether file is an example's or a test's.
func shown(file string) bool {
	return slices.ContainsFunc(strings.Split(path.Dir(file), "/"), func(dir string) bool {
		return dir == "examples" || dir == "testdata"
	})
}

// KeptLine is the line that a policy file has in the comment at its top, alone, to have the rules
// that govern nothing dropped from it by cosign-transform/policy. A comment that only mentions
// the generator, as one that says to keep it away, asks for nothing.
const KeptLine = "# Kept by cosign-transform/policy"

// File returns the one file of dir that FileIn finds.
func File(ctx context.Context, dir *core.Directory) (file string, found bool, err error) {
	return FileIn(ctx, treedirectory.Tree{Directory: dir})
}

// FileIn returns the one file that FilesIn finds in source and whose comment at the top has
// KeptLine, the policy that cosign-transform/policy keeps to what it governs, or false when there
// is none. Any other is a person's alone, such as the patch that Talos nodes verify their images
// by, whose rules name images that no pin does. It fails when several have it, saying which.
func FileIn(ctx context.Context, source tree.Tree) (file string, found bool, err error) {
	files, err := FilesIn(ctx, source)
	if err != nil {
		return "", false, err
	}

	var kept []string

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return "", false, err
		}

		if Kept(contents) {
			kept = append(kept, file)
		}
	}

	switch len(kept) {
	case 0:
		return "", false, nil
	case 1:
		return kept[0], true, nil
	default:
		return "", false, fmt.Errorf("several files have the line %q, %s, where one may",
			KeptLine, strings.Join(kept, ", "))
	}
}

// Kept reports whether the comment above everything else in contents, a policy file, has
// KeptLine, so its rules that govern nothing are dropped.
func Kept(contents string) bool {
	for line := range strings.Lines(contents) {
		line = strings.TrimSpace(line)

		if line == KeptLine {
			return true
		}

		if line != "" && line != "---" && !strings.HasPrefix(line, "#") {
			return false
		}
	}

	return false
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
			return false, fmt.Errorf("read the YAML: %w", err)
		}

		if doc.APIVersion == APIVersion && doc.Kind == Kind {
			return true, nil
		}
	}
}

// WellFormed fails unless image is an image reference as the distribution
// grammar writes one, which is what Talos and the registries take. Match reads
// any other by a guess, so nothing it says of one can be relied on. As Talos
// does, it also refuses one whose first component is a registry only because it
// is not lower-case, such as Foo/bar.
func WellFormed(image string) error {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return fmt.Errorf("%q is no image reference: %w", image, err)
	}

	if domain := reference.Domain(named); !explicitDomain(normalizeDomain(domain)) {
		return fmt.Errorf("%q is no image reference: the registry %q must be lower-case",
			image, domain)
	}

	return nil
}

// ImageRefs returns, for each image pins pin, the references by digest it is
// pinned to, and none for one pinned by no digest. It fails on each pin whose
// image is not WellFormed, and on one that says no repository or writes its image
// as pkg:docker, which nothing here looks up or verifies, naming its line.
func ImageRefs(pins []marker.Pin) (map[string][]string, error) {
	var errs []error

	refs := map[string][]string{}

	for i := range pins {
		image, ok := pins[i].Repository()
		if !ok {
			if isImage(&pins[i]) {
				errs = append(errs, fmt.Errorf("%s: line %d: %s says no registry an image is read "+
					"from: write it pkg:oci/<name>?repository_url=<registry>/<repository>",
					pins[i].File, pins[i].Line, pins[i].Written))
			}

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

// Refs returns what a rule is matched against for each pin of pins: each
// reference by digest an image is pinned to, or the image itself when it is
// pinned by none, the repository of each GitHub release asset, and what
// a rule governs for each other file, as ArchiveSource names it.
func Refs(pins []marker.Pin) ([]string, error) {
	images, err := ImageRefs(pins)
	if err != nil {
		return nil, err
	}

	var refs []string

	for _, image := range slices.Sorted(maps.Keys(images)) {
		if len(images[image]) == 0 {
			refs = append(refs, image)
		}

		refs = append(refs, images[image]...)
	}

	assets, err := ReleaseAssets(pins)
	if err != nil {
		return nil, err
	}

	for i := range assets {
		refs = append(refs, assets[i].Repository())
	}

	return append(refs, Archives(pins)...), nil
}

// isImage reports whether p is of an image, by its purl's type, whatever else the
// purl says.
func isImage(p *marker.Pin) bool {
	return strings.HasPrefix(p.Purl, "pkg:oci/") || strings.HasPrefix(p.Purl, "pkg:docker/")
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
<<<<<<< 5f13890c206fb7f1c069b097bf6446dca144f3ab
// names it, saying which file to name it in. A file whose list of rules is empty,
// as cosign-transform/policy leaves one when nothing pinned needs a rule, has none,
// and one without the list is refused.
=======
// names it, saying which file to name it in.
// A file with an empty list of rules has none; one with no list is refused.
>>>>>>> b1eaed41bde4539fd215143e84d7575b34914061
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

<<<<<<< 5f13890c206fb7f1c069b097bf6446dca144f3ab
		if found == nil {
			return nil, errors.New(file + " has no ImageVerificationConfig with a list of rules")
=======
		if len(found) == 0 && !statesNone(contents) {
			return nil, errors.New(file + " has no ImageVerificationConfig rules: " +
				"one that is to have none says rules: []")
>>>>>>> b1eaed41bde4539fd215143e84d7575b34914061
		}

		for i := range found {
			found[i].File = file
		}

		rules = append(rules, slices.DeleteFunc(found, NamesNone)...)
	}

	return rules, nil
}

// statesNone reports whether contents, which Parse reads, holds an ImageVerificationConfig
// whose list of rules is there and empty, as Prune leaves one that it drops every rule of.
func statesNone(contents string) bool {
	dec := yaml.NewDecoder(bytes.NewBufferString(contents))

	for {
		var doc struct {
			Kind  string    `yaml:"kind"`
			Rules yaml.Node `yaml:"rules"`
		}

		if err := dec.Decode(&doc); err != nil {
			return false
		}

		if doc.Kind == Kind && doc.Rules.Kind == yaml.SequenceNode && len(doc.Rules.Content) == 0 {
			return true
		}
	}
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

	host, rest, ok := strings.Cut(prefix, "/")
	if !ok || rest == "" || !strings.ContainsAny(host, ".:") {
		return "", false
	}

	return Repository(strings.TrimPrefix(p.Value, imageScheme)), true
}

// ReleaseAssets returns every GitHub release asset pins pin, each once, by the
// name it has at its version. It fails on one that no sha256 fixes, and on any other
// file that none does or whose address says nothing a rule governs, which Archives
// would leave out.
func ReleaseAssets(pins []marker.Pin) ([]asset.Asset, error) {
	var (
		assets []asset.Asset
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
			if unread(p) {
				errs = append(errs, fmt.Errorf("%s: line %d: %s says no address a rule can govern: "+
					"write it pkg:generic/<file>?download_url=https://<host>/<path>, or "+
					"pkg:github/<owner>/<repo>?file_name=<file> for a file of a GitHub release",
					p.File, p.Line, p.Written))
			}

			continue
		}

		a, err := asset.Of(repository, name, p.Version, p.Algorithm+":"+p.Digest)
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

// unread reports whether p is of a file that Archives doesn't name: a generic
// package that isn't a commit of a Git repository, or what a sha256 fixes of a GitHub
// one. A package of any other type, as pkg:pypi, is neither a file nor an image, so
// it is not unread.
func unread(p *marker.Pin) bool {
	fixed := p.Algorithm == "sha256"

	switch {
	case strings.HasPrefix(p.Purl, "pkg:generic/"):
		if !fixed && strings.Contains(p.Purl, "vcs_url=") {
			return false
		}
	case !fixed || !strings.HasPrefix(p.Purl, "pkg:github/"):
		return false
	}

	address, _ := p.Archive()
	_, governed := ArchiveSource(address)

	return !governed
}

// Archives returns what a rule governs for the files pinned outside GitHub's
// releases by pins, each once, as ArchiveSource names it. No Sigstore bundle is
// looked for beside such a file, so the rule that governs it can only skip it.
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

// ArchiveSource returns what a rule governs for the file at address: its host and
// path, as dl.example.com/latest/tool.zip for https://dl.example.com/latest/tool.zip.
//
// For one of CodeRabbit's archives in the newest release, as
// https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip, that is its
// release directory. It returns false for an address that is not of a file read over
// https with no login.
func ArchiveSource(address string) (string, bool) {
	if source, ok := codeRabbitSource(address); ok {
		return source, true
	}

	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		strings.Trim(u.Path, "/") == "" {
		return "", false
	}

	return u.Host + u.EscapedPath(), true
}

// codeRabbitSource returns CodeRabbit's release directory, without its scheme, for the
// address of one of its archives in the newest release, and false for any other address.
func codeRabbitSource(address string) (string, bool) {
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

// escaped matches a character of a regular expression that a backslash escapes.
var escaped = regexp.MustCompile(`(?s)\\(.)`)

// unescape returns a regular expression's literal text, without the
// backslashes that escape its metacharacters.
func unescape(expr string) string {
	return escaped.ReplaceAllString(expr, "$1")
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

	if source, ok := codeRabbitSource(bare); ok {
		return source, true
	}

	rawURL, _ := asset.SplitSetter(setter)

	owner, repo, _, err := asset.ParseURL(rawURL)
	if err != nil {
		return "", false
	}

	return asset.Host + "/" + owner + "/" + repo, true
}
