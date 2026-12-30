// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package tags compares the commit that each release's Git tag names with what is signed
// about the release: GitHub's statement of it, the provenance of the archive of its source,
// and that of its images. It reads a remote's tags, a registry's images and the files of an
// archive. Whether a statement verifies is for its caller to ask.
package tags

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
)

// The rules of what Compare finds.
const (
	// RuleMoved is a tag that names another commit than the signed provenance of its
	// release's source or of an image does.
	RuleMoved = "release-tag-moved"
	// RuleMissing is a release with no tag.
	RuleMissing = "release-tag-missing"
	// RuleNoRelease is a tag that no release has.
	RuleNoRelease = "release-missing"
	// RuleNoStatement is a release that GitHub signed no statement of with its tag and the
	// commit the tag names.
	RuleNoStatement = "release-statement-missing"
	// RuleNoArchive is a release without the archive of its source.
	RuleNoArchive = "release-archive-missing"
	// RuleOther is an archive whose provenance is of another file, as another version's.
	RuleOther = "release-archive-other"
	// RuleContent is an archive whose files are not those of the commit.
	RuleContent = "release-archive-content"
	// RuleImageMissing is an image that a release published and that no longer has its version.
	RuleImageMissing = "release-image-missing"
	// RuleNoProvenance is an image, or an archive, that nobody signed provenance of.
	RuleNoProvenance = "release-provenance-missing"
	// RuleSigner is one whose provenance somebody else signed.
	RuleSigner = "release-provenance-signer"
	// RuleSource is one whose provenance names a commit of another repository, or none.
	RuleSource = "release-provenance-source"
)

// Ref returns the name of version's Git tag in full.
func Ref(version string) string { return plumbing.NewTagReferenceName(version).String() }

// version matches a release's tag: not a preview's, as v0.0.0-20261224-abc.
var version = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// Released returns those of names, tags of a Git repository or of an image, that are of a
// release not before since, from the oldest.
func Released(names []string, since string) []string {
	of := slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return !version.MatchString(name) || semver.Compare(name, since) < 0
	})
	semver.Sort(of)

	return of
}

// Image is an image of a release, and what its provenance says.
type Image struct {
	// Name is the image without its tag, as ghcr.io/example/tool, and Version its tag.
	Name, Version string
	// Commits are the ones that provenance signed by who must names. An image that two
	// commits build alike has provenance from each.
	Commits []string
	// Signed is when the last of its provenance was stored, as whoever stored it says.
	Signed time.Time
	// Refused is the rule by which it has none, or empty, and Why says more.
	Refused, Why string
}

// Release is what is known of one version.
type Release struct {
	Version string
	// Commit is the one that its Git tag names, or empty when it has no tag.
	Commit string
	// Made says that a release has the version, and Stated that GitHub signed a statement of
	// it that names the tag and Commit.
	Made, Stated bool
	// Archive is that of the source, or nil when the release is older than any.
	Archive *Archive
	// Images are those that the registry has of the version, and Published the names of those
	// that the release says it published.
	Images    []Image
	Published []string
}

// making is longer than it takes from signing the first image of a release to publishing it.
const making = 2 * time.Hour

// Underway reports whether r may be a release that is still being made at now. Its images
// come first, and its tag and the release once they are there, so before that it looks like
// one whose tag and release were deleted.
func (r *Release) Underway(now time.Time) bool {
	return (r.Commit == "" || !r.Made) && slices.ContainsFunc(r.Images, func(i Image) bool {
		return now.Sub(i.Signed) < making
	})
}

// Compare returns what is wrong with releases, by their version: each must have a tag and a
// release, GitHub's statement, an archive if any of its age does, and the images it says it
// published. All that is signed must name the commit of the tag.
func Compare(releases []Release) []checks.Finding {
	found := make([]checks.Finding, 0, len(releases))

	for i := range releases {
		r := &releases[i]
		add := func(rule, format string, args ...any) {
			found = append(found, checks.Finding{
				URI: Ref(r.Version), Rule: rule, Message: fmt.Sprintf(format, args...),
			})
		}

		r.compareTag(add)
		r.compareArchive(add)
		r.compareImages(add)
	}

	return found
}

// compareTag adds what is wrong with the tag of r.
func (r *Release) compareTag(add func(rule, format string, args ...any)) {
	switch {
	case r.Commit == "" && r.Made:
		add(RuleMissing, "release %s has no Git tag: it was deleted", r.Version)
	case r.Commit == "":
		add(RuleMissing, "%d images have version %s, as %s does, and neither a Git tag nor a "+
			"release has it: they were deleted, or the release ended before it was made",
			len(r.Images), r.Version, r.Images[0].Name)
	case !r.Made:
		add(RuleNoRelease, "tag %s names commit %s, and no release has it: it was deleted, or "+
			"nobody made one", r.Version, r.Commit)
	case !r.Stated:
		add(RuleNoStatement, "tag %s names commit %s, and GitHub signed no statement that release "+
			"%s was made from it: the tag was moved, or the release is not immutable",
			r.Version, r.Commit, r.Version)
	}
}

// compareArchive adds what is wrong with the archive of r's source.
func (r *Release) compareArchive(add func(rule, format string, args ...any)) {
	switch {
	case r.Archive == nil:
	case r.Archive.Refused != "":
		add(r.Archive.Refused, "the source of release %s: %s", r.Version, r.Archive.Why)
	case r.Commit != "" && r.Archive.Commit != r.Commit:
		add(RuleMoved, "tag %s names commit %s, and the provenance of its release's source says "+
			"%s", r.Version, r.Commit, r.Archive.Commit)
	}
}

// compareImages adds what is wrong with the images of r.
func (r *Release) compareImages(add func(rule, format string, args ...any)) {
	for _, name := range r.Published {
		if !slices.ContainsFunc(r.Images, func(i Image) bool { return i.Name == name }) {
			add(RuleImageMissing, "release %s published %s, and the registry has no public image of "+
				"that name and version: it was deleted, or made private", r.Version, name)
		}
	}

	for i := range r.Images {
		image := &r.Images[i]

		switch {
		case image.Refused != "":
			add(image.Refused, "%s:%s: %s", image.Name, r.Version, image.Why)
		case r.Commit != "" && !slices.Contains(image.Commits, r.Commit):
			add(RuleMoved, "tag %s names commit %s, and the provenance of %s says it was built from %s",
				r.Version, r.Commit, image.Name, strings.Join(image.Commits, " and "))
		}
	}
}

// Commits returns the commits of repository, as https://github.com/example/tool, that the
// SLSA provenance of envelopes says an image was built from, sorted. envelopes are what
// cosign verify-attestation prints of the ones that verified, a DSSE envelope to a line. It
// fails for one that names no commit of repository, since it is then of another source.
func Commits(envelopes, repository string) ([]string, error) {
	var commits []string

	for line := range strings.Lines(envelopes) {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var envelope struct {
			// Go decodes the base64 of a field of bytes.
			Payload []byte `json:"payload"`
		}
		if err := json.Unmarshal([]byte(line), &envelope); err != nil {
			return nil, fmt.Errorf("read a provenance's envelope: %w", err)
		}

		commit, err := commitOf(envelope.Payload, repository)
		if err != nil {
			return nil, err
		}

		commits = append(commits, commit)
	}

	if len(commits) == 0 {
		return nil, fmt.Errorf("no provenance to read a commit of %s from", repository)
	}

	slices.Sort(commits)

	return slices.Compact(commits), nil
}

// fullCommit matches a commit in full, by SHA-1 or SHA-256.
var fullCommit = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// commitOf returns the commit of repository that statement, an in-toto one of SLSA
// provenance, says was built.
func commitOf(statement []byte, repository string) (string, error) {
	var provenance struct {
		Predicate struct {
			BuildDefinition struct {
				ResolvedDependencies []struct {
					URI    string            `json:"uri"`
					Digest map[string]string `json:"digest"`
				} `json:"resolvedDependencies"`
			} `json:"buildDefinition"`
		} `json:"predicate"`
	}
	if err := json.Unmarshal(statement, &provenance); err != nil {
		return "", fmt.Errorf("read a provenance: %w", err)
	}

	var sources []string

	for _, source := range provenance.Predicate.BuildDefinition.ResolvedDependencies {
		// The ref it was built at follows the repository, after an @.
		from, _, _ := strings.Cut(source.URI, "@")
		if commit := source.Digest["gitCommit"]; from == "git+"+repository &&
			fullCommit.MatchString(commit) {
			return commit, nil
		}

		sources = append(sources, source.URI)
	}

	return "", fmt.Errorf("a provenance names no commit of %s, but %q", repository, sources)
}
