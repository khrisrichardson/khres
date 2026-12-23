// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
)

// ReleaseHost is the host of the release URLs a setter names.
const ReleaseHost = "github.com"

// GitHubRelease identifies one asset of a GitHub repository's releases.
type GitHubRelease struct {
	// URL is where GitHub serves the asset of the latest release, e.g.
	// https://github.com/example/tool/releases/latest/download/tool-linux-amd64.
	// It is also the setter name, and gives Owner, Repo and Asset when they are empty.
	// The default is the name of the Transformer.
	// +optional
	URL string `json:"url,omitempty" yaml:"url,omitempty"`

	// Owner is the user or organization that owns the repository.
	// +optional
	Owner string `json:"owner,omitempty" yaml:"owner,omitempty"`

	// Repo is the repository's name.
	// +optional
	Repo string `json:"repo,omitempty" yaml:"repo,omitempty"`

	// Asset is a pattern, in path.Match syntax, that must match exactly one asset of a
	// release, such as gosec_*_linux_amd64.tar.gz for an asset named after its version.
	// +optional
	Asset string `json:"asset,omitempty" yaml:"asset,omitempty"`
}

// ParseURL returns the owner, repository and asset pattern of a latest-release download
// URL, https://github.com/<owner>/<repo>/releases/latest/download/<asset>.
func ParseURL(rawURL string) (owner, repo, asset string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", "", err
	}

	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if u.Scheme != "https" || !strings.EqualFold(u.Hostname(), ReleaseHost) ||
		u.RawQuery != "" || u.Fragment != "" || len(parts) != 6 ||
		parts[2] != "releases" || parts[3] != "latest" || parts[4] != "download" || parts[5] == "" {
		return "", "", "", fmt.Errorf(
			"%s is not https://%s/<owner>/<repo>/releases/latest/download/<asset>", rawURL, ReleaseHost)
	}

	return parts[0], parts[1], parts[5], nil
}

// ValidOwner reports whether owner is a valid GitHub user or organization name: letters,
// digits and single hyphens, neither first nor last, at most 39 characters.
func ValidOwner(owner string) bool {
	if owner == "" || len(owner) > 39 || owner[0] == '-' || owner[len(owner)-1] == '-' ||
		strings.Contains(owner, "--") {
		return false
	}

	return strings.Trim(owner, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") == ""
}

// ValidRepo reports whether repo is a valid GitHub repository name: letters, digits,
// hyphens, underscores and periods, at most 100 characters, and not . or ...
func ValidRepo(repo string) bool {
	if repo == "" || len(repo) > 100 || repo == "." || repo == ".." {
		return false
	}

	const allowed = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_."

	return strings.Trim(repo, allowed) == ""
}

// ValidAsset reports whether asset is a well-formed path.Match pattern for one file name.
func ValidAsset(asset string) bool {
	if asset == "" || strings.ContainsAny(asset, "/\\") {
		return false
	}

	_, err := path.Match(asset, "")

	return err == nil
}

// The suffixes a release asset setter may carry. Each pins part of what the bare
// setter pins, tag@digest.
const (
	// SuffixTag is the release's tag.
	SuffixTag = ":tag"
	// SuffixDigest is the asset's digest.
	SuffixDigest = "@digest"
	// SuffixAsset is the asset's name.
	SuffixAsset = "?asset"
)

var (
	// setterSuffixes are the suffixes a release asset setter may carry.
	setterSuffixes = []string{SuffixTag, SuffixDigest, SuffixAsset}
	// TagSuffixes are the suffixes whose values name the tag.
	TagSuffixes = []string{SuffixTag}
	// ContentSuffixes are the suffixes whose values name what the tag names, the
	// asset's digest, so a release whose asset was replaced keeps the one and
	// changes the other.
	ContentSuffixes = []string{SuffixDigest}
)

// SplitSetter splits a release asset setter into its URL and its suffix, "" for the
// bare setter.
func SplitSetter(setter string) (rawURL, suffix string) {
	for _, s := range setterSuffixes {
		if u, ok := strings.CutSuffix(setter, s); ok {
			return u, s
		}
	}

	return setter, ""
}

// Asset is one asset of a GitHub release, at a tag, with its digest.
type Asset struct {
	Owner, Repo, Name string
	Tag               string
	// Digest is the asset's sha256 digest, sha256:<hex>.
	Digest string
}

// AssetOf returns the asset name of the release tag of repository, owner/repo, with
// digest, sha256:<hex>. It fails when they name no asset GitHub can serve.
func AssetOf(repository, name, tag, digest string) (Asset, error) {
	owner, repo, _ := strings.Cut(repository, "/")
	if !ValidOwner(owner) || !ValidRepo(repo) || !ValidAsset(name) {
		return Asset{}, fmt.Errorf("%s of %s names no file of a GitHub release", name, repository)
	}

	return Asset{Owner: owner, Repo: repo, Name: name, Tag: tag, Digest: digest}, nil
}

// Repository returns github.com/<owner>/<repo>, which a signer policy matches.
func (a *Asset) Repository() string {
	return ReleaseHost + "/" + a.Owner + "/" + a.Repo
}

// URL returns where GitHub serves the asset of the release at its tag.
func (a *Asset) URL() string {
	return "https://" + a.Repository() + "/releases/download/" + a.Tag + "/" + a.Name
}

// PinnedAsset returns the asset a bare release asset setter pins with value,
// tag@sha256:<hex>. ok is false for a setter that names no release asset, or names one
// with a suffix, which pins only part of it. A bare setter pinned to anything but
// tag@sha256:<hex> fails, since its pin would not be immutable.
func PinnedAsset(setter, value string) (a Asset, ok bool, err error) {
	rawURL, suffix := SplitSetter(setter)

	owner, repo, name, isAsset := splitURL(rawURL)
	if !isAsset || suffix != "" {
		return Asset{}, false, nil
	}

	tag, digest, found := strings.Cut(value, "@")
	if !found || tag == "" || !strings.HasPrefix(digest, "sha256:") {
		return Asset{}, false, fmt.Errorf("%s is pinned to %q, not tag@sha256:<hex>, so the pin is "+
			"not immutable", setter, value)
	}

	return Asset{Owner: owner, Repo: repo, Name: name, Tag: tag, Digest: digest}, true, nil
}

// splitURL is ParseURL for a caller that only asks whether rawURL names a release
// asset: a URL that does not is not an error to it.
func splitURL(rawURL string) (owner, repo, asset string, ok bool) {
	owner, repo, asset, err := ParseURL(rawURL)

	return owner, repo, asset, err == nil
}

// PinnedAssets returns, once each, the assets the bare release asset setters of
// pinned pin, given what each setter pins, by setter. An asset named by a
// pattern, such as shellcheck-*.linux.x86_64.tar.gz, takes its file name from
// the ?asset setter of the same URL, which pins the name the pattern matched;
// one with no such setter fails, since nothing names the file to download.
func PinnedAssets(pinned map[string]string) ([]Asset, error) {
	var (
		assets []Asset
		errs   []error
	)

	for _, setter := range slices.Sorted(maps.Keys(pinned)) {
		a, ok, err := PinnedAsset(setter, pinned[setter])
		if err != nil {
			errs = append(errs, err)

			continue
		}

		if !ok {
			continue
		}

		if strings.ContainsAny(a.Name, "*?[") {
			name, named := pinned[setter+"?asset"]
			if !named || !ValidAsset(name) || strings.ContainsAny(name, "*?[") {
				errs = append(errs, fmt.Errorf("%s names its asset by a pattern, and no %s?asset "+
					"setter pins the name it matched", setter, setter))

				continue
			}

			a.Name = name
		}

		if !slices.Contains(assets, a) {
			assets = append(assets, a)
		}
	}

	return assets, errors.Join(errs...)
}
