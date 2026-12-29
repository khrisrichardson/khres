// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Lookups ask the source of a pin what it holds now. The error of each is why
// it cannot say.
type Lookups struct {
	// Commit returns the commit that tag names in the Git repository at url, and
	// false when the repository has no such tag.
	Commit func(ctx context.Context, url, tag string) (commit string, ok bool, err error)
	// Tags returns the commit each tag of the Git repository at url names, by tag.
	Tags func(ctx context.Context, url string) (commits map[string]string, err error)
	// Branch returns the commit at the head of the branch name of the Git repository at
	// url, and false when the repository has no such branch.
	Branch func(ctx context.Context, url, name string) (commit string, ok bool, err error)
	// Contains reports whether descendant, a commit of the Git repository at url, is
	// ancestor or comes after it.
	Contains func(ctx context.Context, url, descendant, ancestor string) (bool, error)
	// Uses reports whether the Git repository at url has, at commit, a GitHub Action, a
	// workflow or a Dagger module at path. Without it, no path is looked up.
	Uses func(ctx context.Context, url, commit, path string) (bool, error)
	// Digest returns the digest, sha256:<hex>, that tag names in an image
	// repository, the index's for an image of several platforms, and false when
	// the repository has no such tag.
	Digest func(ctx context.Context, repository, tag string) (digest string, ok bool, err error)
	// Approval returns why of, pins of one package, move only when someone approves it, or
	// nothing when they need no approval. Without it, none does.
	Approval func(of []marker.Pin) (why string)
	// Skipped returns why something else moves the pin, so that no lookup is asked about it
	// and nothing here moves it, or nothing when that is not so. Without it, it is so of
	// none.
	Skipped func(pin *marker.Pin) (why string)
	// Group returns the name of the group that of, pins of one package, move with, or
	// nothing when they move alone. Without it, every pin does.
	Group func(of []marker.Pin) (name string)
	// OneVersion says of a group, by its name, whether its pins are to be at one version.
	// Those of a group it does not name are when they are at one now.
	OneVersion map[string]bool
	// Outside returns what says why the update policy keeps of, pins of one package, from
	// a version, or nothing when it does not. It returns nil when something other than the
	// policy says which versions they may move to. Without it, every version is allowed.
	Outside func(of []marker.Pin) func(version string) (why string)
	// TooNew returns why of, pins of one package, wait to move to image,
	// repository@digest, as one built too recently does, or nothing when they need not.
	// Without it, none waits.
	TooNew func(ctx context.Context, of []marker.Pin, image string) (why string, err error)
	// Rejects returns why the workspace's rule for who may sign image,
	// repository:tag@digest, rejects it, or nothing when it accepts it.
	Rejects func(ctx context.Context, image string) (why string, err error)
	// File reads a file of a GitHub release and returns its digests, and false
	// when there is no such release or no such file in it.
	File func(ctx context.Context, file ReleaseFile) (sums Sums, ok bool, err error)
	// RejectsFile returns why the workspace's rule for who may sign file rejects
	// it at digest, or nothing when it accepts it.
	RejectsFile func(ctx context.Context, file ReleaseFile, digest string) (why string, err error)
	// Archives read an archive served outside GitHub at a version, by the host that
	// serves it.
	Archives map[string]ReadArchive
	// RejectsArchive returns why the workspace's rule for who may sign the archives
	// at address, which names the newest release's, rejects them, or nothing when it
	// accepts them.
	RejectsArchive func(ctx context.Context, address string) (why string, err error)
	// Versions read how a version of a package stands, for a pin that holds a version
	// alone, by the start of the package's purl, such as pkg:npm/.
	Versions map[string]ReadVersion
}

// ReleaseFile is a file of the GitHub release of a repository, owner/name, at a
// tag.
type ReleaseFile struct {
	Repository, Tag, Name string
}

// Sums are the digests of a file, sha256:<hex>.
type Sums struct {
	// Digest is that of the bytes read.
	Digest string
	// Listed are those its publisher says the file has, by what lists them.
	Listed []Listed
}

// Listed is a digest that By, such as SHA256SUMS, lists for a file.
type Listed struct {
	By, Digest string
}

// lookup returns the rule and the reason by which what an entry offers is not what its
// source has, is outside the update policy or too new, or is signed by no one its rule
// accepts, and nothing when none is so.
type lookup func(ctx context.Context, e *entry) (rule, message string, err error)

// of returns the lookup for pins, those e is about, or nil when there is none for their
// kind, and whether that lookup says itself that what e offers is newer, as only a commit's
// source can.
func (ask *Lookups) of(pins []marker.Pin, e *entry) (look lookup, orders bool) {
	p := &pins[0]
	if address, ok := repositoryOf(p); ok {
		_, named := p.TagCommit()

		switch {
		case p.Digest != "" && p.Digest == p.Version:
			return func(ctx context.Context, e *entry) (rule, message string, err error) {
				return ask.action(ctx, e, pins, address)
			}, true
		case named && (p.Branch || e.offered.NewValue == e.version):
			return func(ctx context.Context, e *entry) (rule, message string, err error) {
				return ask.branch(ctx, e, pins, address)
			}, true
		}
	}

	return ask.ordered(pins), false
}

// repositoryOf returns the address of the GitHub repository p pins a tag, a branch or a
// commit of, and false when it pins something else, as a file of a release.
func repositoryOf(p *marker.Pin) (address string, ok bool) {
	// What a subpath names is a part of the source, whose versions are the source's.
	purl, _, _ := strings.Cut(p.Purl, "#")
	repository, onGitHub := strings.CutPrefix(purl, github)

	return "https://github.com/" + repository, onGitHub && !strings.Contains(repository, "?")
}

// ordered returns the lookup for pins, of one package whose versions have an order, or
// nil when there is none for their kind.
func (ask *Lookups) ordered(pins []marker.Pin) lookup {
	p := &pins[0]

	if image, ok := p.Image(); ok {
		return func(ctx context.Context, e *entry) (rule, message string, err error) {
			return ask.image(ctx, e, pins, image)
		}
	}

	if _, _, ok := p.ReleaseFile(); ok {
		return func(ctx context.Context, e *entry) (rule, message string, err error) {
			return ask.file(ctx, e, p)
		}
	}

	if address, ok := p.Archive(); ok {
		return ask.archive(address)
	}

	address, inGit := repositoryOf(p)
	_, fixed := p.TagCommit()

	switch {
	case inGit && (fixed || p.Digest == ""):
		return func(ctx context.Context, e *entry) (rule, message string, err error) {
			return ask.tag(ctx, e, address, fixed)
		}
	case p.Digest != "":
		return nil
	}

	purl, _, _ := strings.Cut(p.Purl, "#")

	for prefix, read := range ask.Versions {
		if escaped, ok := strings.CutPrefix(purl, prefix); ok {
			return func(ctx context.Context, e *entry) (rule, message string, err error) {
				return version(ctx, e, escaped, read)
			}
		}
	}

	return nil
}

// version looks up the version e offers of a package, the rest of whose purl is
// escaped, with read.
func version(
	ctx context.Context, e *entry, escaped string, read ReadVersion,
) (rule, message string, err error) {
	name, err := url.PathUnescape(escaped)
	if err != nil {
		return "", "", err
	}

	standing, err := read(ctx, name, e.offered.NewValue)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("look up version %s: %w", e.offered.NewValue, err)
	case standing.Missing != "":
		return RuleMissing, fmt.Sprintf("%s has no version %s, which the report offers: %s",
			e.purl, e.offered.NewValue, standing.Missing), nil
	case standing.Withdrawn != "":
		return RuleWithdrawn, fmt.Sprintf("%s %s is withdrawn: %s", e.purl, e.offered.NewValue,
			standing.Withdrawn), nil
	}

	return "", "", nil
}

// tag looks up the tag e offers of the Git repository at address, and holds its
// commit to the report's when the pin has a commit, as fixed says.
func (ask *Lookups) tag(
	ctx context.Context, e *entry, address string, fixed bool,
) (rule, message string, err error) {
	commit, ok, err := ask.Commit(ctx, address, e.offered.NewValue)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("look up tag %s: %w", e.offered.NewValue, err)
	case !ok:
		return RuleMissing, noTag(e), nil
	case fixed && commit != e.offered.NewDigest:
		return RuleCommit, fmt.Sprintf("tag %s of %s names commit %s, and the report says %q",
			e.offered.NewValue, e.purl, commit, e.offered.NewDigest), nil
	}

	return "", "", nil
}

// image looks up the image of repository that e offers pins.
func (ask *Lookups) image(
	ctx context.Context, e *entry, pins []marker.Pin, repository string,
) (rule, message string, err error) {
	digest, ok, err := ask.Digest(ctx, repository, e.offered.NewValue)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("look up tag %s: %w", e.offered.NewValue, err)
	case !ok:
		return RuleMissing, noTag(e), nil
	case digest != "sha256:"+e.offered.NewDigest:
		return RuleDigest, fmt.Sprintf("tag %s of %s names digest %s, and the report says %q",
			e.offered.NewValue, e.purl, digest, e.offered.NewDigest), nil
	}

	// A tag its publisher moves to each release keeps no older build to wait on.
	if ask.TooNew != nil && e.offered.NewValue != e.version {
		waits, ageErr := ask.TooNew(ctx, pins, repository+"@"+digest)

		switch {
		case ageErr != nil:
			return "", "", fmt.Errorf("find how old %s is: %w", e.offered.NewValue, ageErr)
		case waits != "":
			return RuleTooNew, fmt.Sprintf("%s waits: %s", e.offered.NewValue, waits), nil
		}
	}

	why, err := ask.Rejects(ctx, repository+":"+e.offered.NewValue+"@"+digest)

	return signed(e, why, err)
}

// file looks up the file of the release e offers that p, a pin at an earlier one,
// follows. The digest it finds is the one e offers then, which the report may
// leave out.
func (ask *Lookups) file(
	ctx context.Context, e *entry, p *marker.Pin,
) (rule, message string, err error) {
	next := *p
	next.Version = e.offered.NewValue
	repository, name, _ := next.ReleaseFile()
	file := ReleaseFile{Repository: repository, Tag: e.offered.NewValue, Name: name}

	sums, ok, err := ask.File(ctx, file)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("read %s of release %s: %w", name, file.Tag, err)
	case !ok:
		return RuleMissing, fmt.Sprintf("%s has no release %s with a file %s, which the report offers",
			repository, file.Tag, name), nil
	}

	of := fmt.Sprintf("%s of release %s of %s", name, file.Tag, repository)
	if rule, message = hashed(e, of, sums); rule != "" {
		return rule, message, nil
	}

	why, err := ask.RejectsFile(ctx, file, sums.Digest)

	return signed(e, why, err)
}

// archive returns the lookup of the archives at address, which names the newest
// release's, or nil when nothing reads those of its host. The digest it finds is
// the one an entry offers then, as file's is.
func (ask *Lookups) archive(address string) lookup {
	at, err := url.Parse(address)
	if err != nil {
		return nil
	}

	read, ok := ask.Archives[at.Host]
	if !ok {
		return nil
	}

	return func(ctx context.Context, e *entry) (rule, message string, err error) {
		sums, ok, err := read(ctx, address, e.offered.NewValue)

		switch {
		case err != nil:
			return "", "", fmt.Errorf("read %s at %s: %w", address, e.offered.NewValue, err)
		case !ok:
			return RuleMissing, fmt.Sprintf("%s has no version %s, which the report offers", address,
				e.offered.NewValue), nil
		}

		rule, message = hashed(e, fmt.Sprintf("%s at %s", address, e.offered.NewValue), sums)
		if rule != "" {
			return rule, message, nil
		}

		why, err := ask.RejectsArchive(ctx, address)

		return signed(e, why, err)
	}
}

// hashed returns the rule and the reason by which sums, those read of the file
// that of names, are not what their publisher lists or the report says. When they
// are, their digest is the one e offers.
func hashed(e *entry, of string, sums Sums) (rule, message string) {
	for _, l := range sums.Listed {
		if l.Digest != sums.Digest {
			return RuleChecksum, fmt.Sprintf("%s has digest %s, and %s lists %s: find out why "+
				"before pinning either", of, sums.Digest, l.By, l.Digest)
		}
	}

	digest := hexOf(sums.Digest)
	if e.offered.NewDigest != "" && e.offered.NewDigest != digest {
		return RuleDigest, fmt.Sprintf("%s has digest %s, and the report says %q", of, sums.Digest,
			e.offered.NewDigest)
	}

	e.offered.NewDigest = digest

	return "", ""
}

// signed returns what asking why a rule rejects what e offers came to.
func signed(e *entry, why string, err error) (rule, message string, failed error) {
	switch {
	case err != nil:
		return "", "", fmt.Errorf("verify the signature of %s: %w", e.offered.NewValue, err)
	case why != "":
		return RuleSignature, why, nil
	}

	return "", "", nil
}

// noTag says that the source of e has no tag of the version it offers.
func noTag(e *entry) string {
	return fmt.Sprintf("%s has no tag %s, which the report offers", e.purl, e.offered.NewValue)
}
