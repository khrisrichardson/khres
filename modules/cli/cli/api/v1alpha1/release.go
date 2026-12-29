// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import "github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"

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

// ReleaseHost is asset.Host.
const ReleaseHost = asset.Host

// The suffixes a release asset setter may carry, which package asset describes.
const (
	// SuffixTag is asset.SuffixTag.
	SuffixTag = asset.SuffixTag
	// SuffixDigest is asset.SuffixDigest.
	SuffixDigest = asset.SuffixDigest
	// SuffixAsset is asset.SuffixAsset.
	SuffixAsset = asset.SuffixAsset
)

var (
	// TagSuffixes are asset.TagSuffixes.
	TagSuffixes = asset.TagSuffixes
	// ContentSuffixes are asset.ContentSuffixes.
	ContentSuffixes = asset.ContentSuffixes
)

// Asset is asset.Asset.
type Asset = asset.Asset

// ParseURL is asset.ParseURL.
func ParseURL(rawURL string) (owner, repo, name string, err error) {
	return asset.ParseURL(rawURL)
}

// ValidOwner is asset.ValidOwner.
func ValidOwner(owner string) bool { return asset.ValidOwner(owner) }

// ValidRepo is asset.ValidRepo.
func ValidRepo(repo string) bool { return asset.ValidRepo(repo) }

// ValidAsset is asset.ValidName.
func ValidAsset(name string) bool { return asset.ValidName(name) }

// SplitSetter is asset.SplitSetter.
func SplitSetter(setter string) (rawURL, suffix string) { return asset.SplitSetter(setter) }

// AssetOf is asset.Of.
func AssetOf(repository, name, tag, digest string) (Asset, error) {
	return asset.Of(repository, name, tag, digest)
}

// PinnedAsset is asset.PinnedAsset.
func PinnedAsset(setter, value string) (a Asset, ok bool, err error) {
	return asset.PinnedAsset(setter, value)
}

// PinnedAssets is asset.PinnedAssets.
func PinnedAssets(pinned map[string]string) ([]Asset, error) { return asset.PinnedAssets(pinned) }
