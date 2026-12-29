// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package tags compares the commit that each release's Git tag names with the one its
// images' provenance does. It reads a remote's tags and a registry's images. Whether a
// provenance verifies is for its caller to ask, and Commits reads one that did.
package tags

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
)

// The rules of what Compare finds.
const (
	// RuleMoved is a tag that names another commit than its release's images do.
	RuleMoved = "release-tag-moved"
	// RuleMissing is a release with images and no tag.
	RuleMissing = "release-tag-missing"
	// RuleNoImages is a tag with no image, which no release made.
	RuleNoImages = "release-images-missing"
	// RuleImageMissing is an image that a release published and that no longer has its version.
	RuleImageMissing = "release-image-missing"
	// RuleNoProvenance is an image that nobody signed provenance of.
	RuleNoProvenance = "release-provenance-missing"
	// RuleSigner is an image whose provenance somebody else signed.
	RuleSigner = "release-provenance-signer"
	// RuleSource is an image whose provenance names a commit of another repository, or none.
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
	// Refused is the rule by which it has none, or empty, and Why says more.
	Refused, Why string
}

// Compare returns what is wrong with the releases that commits, a Git repository's by the
// tag that names each, and images have: a tag and each image of its version must name the
// same commit, and neither may be without the other. published holds the names of the images
// that each release says it published, by its version, and each must be among images. All
// three hold the releases to compare and no others.
func Compare(
	commits map[string]string, images []Image, published map[string][]string,
) []checks.Finding {
	of := map[string][]Image{}
	for version := range commits {
		of[version] = nil
	}

	for i := range images {
		of[images[i].Version] = append(of[images[i].Version], images[i])
	}

	versions := slices.Collect(maps.Keys(of))
	semver.Sort(versions)

	found := make([]checks.Finding, 0, len(versions))

	for _, version := range versions {
		found = append(found, compareOne(version, commits[version], of[version], published[version])...)
	}

	return found
}

// compareOne is Compare of one version, whose tag names commit, or nothing when it has none.
func compareOne(version, commit string, images []Image, published []string) []checks.Finding {
	var found []checks.Finding

	add := func(rule, format string, args ...any) {
		found = append(found, checks.Finding{
			URI: Ref(version), Rule: rule, Message: fmt.Sprintf(format, args...),
		})
	}

	if len(images) == 0 {
		add(RuleNoImages, "tag %s names commit %s, and no image has that version: no release made it, "+
			"or its images are gone", version, commit)
	}

	if commit == "" {
		add(RuleMissing, "%d images have version %s, as %s does, and no Git tag names it: it was "+
			"deleted, or its release ended before it was tagged", len(images), version, images[0].Name)
	}

	for _, name := range published {
		if !slices.ContainsFunc(images, func(i Image) bool { return i.Name == name }) {
			add(RuleImageMissing, "release %s published %s, and the registry has no public image of "+
				"that name and version: it was deleted, or made private", version, name)
		}
	}

	for i := range images {
		image := &images[i]

		switch {
		case image.Refused != "":
			add(image.Refused, "%s:%s: %s", image.Name, version, image.Why)
		case commit != "" && !slices.Contains(image.Commits, commit):
			add(RuleMoved, "tag %s names commit %s, and the provenance of %s says it was built from %s",
				version, commit, image.Name, strings.Join(image.Commits, " and "))
		}
	}

	return found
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
