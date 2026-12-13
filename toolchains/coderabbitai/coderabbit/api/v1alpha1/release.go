// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"fmt"
	"net/url"
	"strings"
)

// ReleaseHost is the host CodeRabbit serves the CLI's releases from.
const ReleaseHost = "cli.coderabbit.ai"

// Releases is where CodeRabbit serves the CLI's releases: latest/VERSION names
// the newest, and <version>/SHA256SUMS the digest of each archive of it, at
// <version>/<archive>.
const Releases = "https://" + ReleaseHost + "/releases"

// Release identifies one archive of the CodeRabbit CLI's releases.
type Release struct {
	// URL names the archive of the latest release, e.g.
	// https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip. It is
	// also the setter name, and gives Archive when it is empty. The default is
	// the name of the Transformer.
	// +optional
	URL string `json:"url,omitempty" yaml:"url,omitempty"`

	// Archive is the file name of the archive, such as coderabbit-linux-x64.zip.
	// +optional
	Archive string `json:"archive,omitempty" yaml:"archive,omitempty"`
}

// ParseURL returns the archive a latest-release URL names,
// https://cli.coderabbit.ai/releases/latest/<archive>.
func ParseURL(rawURL string) (archive string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if u.Scheme != "https" || !strings.EqualFold(u.Hostname(), ReleaseHost) ||
		u.RawQuery != "" || u.Fragment != "" || len(parts) != 3 ||
		parts[0] != "releases" || parts[1] != "latest" || !ValidArchive(parts[2]) {
		return "", fmt.Errorf("%s is not %s/latest/<archive>", rawURL, Releases)
	}

	return parts[2], nil
}

// ValidArchive reports whether archive is one file name: no path, and none of
// the names VERSION and SHA256SUMS that the release directory keeps beside its
// archives.
func ValidArchive(archive string) bool {
	return archive != "" && archive != "." && archive != ".." &&
		archive != "VERSION" && archive != "SHA256SUMS" &&
		!strings.ContainsAny(archive, "/\\?#:@")
}

// The suffixes a release setter may carry. Each pins part of what the bare
// setter pins, version@digest.
const (
	// SuffixTag is the release's version.
	SuffixTag = ":tag"
	// SuffixDigest is the archive's digest.
	SuffixDigest = "@digest"
)

var (
	// TagSuffixes are the suffixes whose values name the version.
	TagSuffixes = []string{SuffixTag}
	// ContentSuffixes are the suffixes whose values name what the version names,
	// the archive's digest, so a release whose archive was replaced keeps the one
	// and changes the other.
	ContentSuffixes = []string{SuffixDigest}
)
