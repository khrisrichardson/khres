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
	// Digest returns the digest, sha256:<hex>, that tag names in an image
	// repository, the index's for an image of several platforms, and false when
	// the repository has no such tag.
	Digest func(ctx context.Context, repository, tag string) (digest string, ok bool, err error)
	// Rejects returns why the workspace's rule for who may sign image,
	// repository:tag@digest, rejects it, or nothing when it accepts it.
	Rejects func(ctx context.Context, image string) (why string, err error)
	// File reads a file of a GitHub release and returns its digests, and false
	// when there is no such release or no such file in it.
	File func(ctx context.Context, file ReleaseFile) (sums Sums, ok bool, err error)
	// RejectsFile returns why the workspace's rule for who may sign file rejects
	// it at digest, or nothing when it accepts it.
	RejectsFile func(ctx context.Context, file ReleaseFile, digest string) (why string, err error)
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
	// Listed are those the release says the file has, by what lists them.
	Listed []Listed
}

// Listed is a digest that By, such as SHA256SUMS, lists for a file.
type Listed struct {
	By, Digest string
}

// lookup returns the rule and the reason by which what an entry offers is not
// what its source has, or is signed by no one its rule accepts, and nothing when
// neither is so.
type lookup func(ctx context.Context, e *entry) (rule, message string, err error)

// of returns the lookup for pins of p's kind, or nil when there is none.
func (ask *Lookups) of(p *marker.Pin) lookup {
	if image, ok := p.Image(); ok {
		return func(ctx context.Context, e *entry) (rule, message string, err error) {
			return ask.image(ctx, e, image)
		}
	}

	if _, _, ok := p.ReleaseFile(); ok {
		return func(ctx context.Context, e *entry) (rule, message string, err error) {
			return ask.file(ctx, e, p)
		}
	}

	repository, onGitHub := strings.CutPrefix(p.Purl, github)
	_, fixed := p.TagCommit()

	switch {
	case onGitHub && (fixed || p.Digest == "" && !strings.Contains(repository, "?")):
		return func(ctx context.Context, e *entry) (rule, message string, err error) {
			return ask.tag(ctx, e, "https://github.com/"+repository, fixed)
		}
	case p.Digest != "":
		return nil
	}

	for prefix, read := range ask.Versions {
		if escaped, ok := strings.CutPrefix(p.Purl, prefix); ok {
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

// image looks up the image e offers of repository.
func (ask *Lookups) image(
	ctx context.Context, e *entry, repository string,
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

	for _, l := range sums.Listed {
		if l.Digest != sums.Digest {
			return RuleChecksum, fmt.Sprintf("%s of release %s of %s has digest %s, and %s lists %s: "+
				"find out why before pinning either", name, file.Tag, repository, sums.Digest, l.By,
				l.Digest), nil
		}
	}

	digest := hexOf(sums.Digest)
	if e.offered.NewDigest != "" && e.offered.NewDigest != digest {
		return RuleDigest, fmt.Sprintf("%s of release %s of %s has digest %s, and the report says %q",
			name, file.Tag, repository, sums.Digest, e.offered.NewDigest), nil
	}

	e.offered.NewDigest = digest

	why, err := ask.RejectsFile(ctx, file, sums.Digest)

	return signed(e, why, err)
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
