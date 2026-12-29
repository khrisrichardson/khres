// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package archive names one archive of the CodeRabbit CLI's releases, and the
// setters that pin it. It imports the standard library alone and reads no network.
package archive

import (
	"fmt"
	"net/url"
	"strings"
)

// Host is the host CodeRabbit serves the CLI's releases from.
const Host = "cli.coderabbit.ai"

// Releases is where CodeRabbit serves the CLI's releases: latest/VERSION names
// the newest, and <version>/SHA256SUMS the digest of each archive of it, at
// <version>/<archive>.
const Releases = "https://" + Host + "/releases"

// ParseURL returns the archive a latest-release URL names,
// https://cli.coderabbit.ai/releases/latest/<archive>.
func ParseURL(rawURL string) (name string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if u.Scheme != "https" || !strings.EqualFold(u.Hostname(), Host) ||
		u.RawQuery != "" || u.Fragment != "" || len(parts) != 3 ||
		parts[0] != "releases" || parts[1] != "latest" || !ValidName(parts[2]) {
		return "", fmt.Errorf("%s is not %s/latest/<archive>", rawURL, Releases)
	}

	return parts[2], nil
}

// ValidName reports whether name is one file name: no path, and none of
// the names VERSION and SHA256SUMS that the release directory keeps beside its
// archives.
func ValidName(name string) bool {
	return name != "" && name != "." && name != ".." &&
		name != "VERSION" && name != "SHA256SUMS" &&
		!strings.ContainsAny(name, "/\\?#:@")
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
