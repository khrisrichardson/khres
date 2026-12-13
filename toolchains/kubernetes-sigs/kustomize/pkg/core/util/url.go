// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package util normalizes the repository URLs the KRM function libraries key
// their registries and caches by, and hides their passwords for logging.
package util

import (
	"net/url"
	"strings"
)

// NormalizeURL returns a canonical form of a repository URL for use as a registry or cache key.
// A URL whose path has a segment ending in ".git" keeps what it names up to that segment, as
// written. Any other keeps its scheme and lower-cased host, and its path, which on github.com
// and gitlab.com is cut to owner/repo; credentials, query and fragment go. Text that is not an
// absolute URL, such as git@host:org/repo.git, is cut after a ".git" segment the same way, or
// else only loses a trailing slash.
func NormalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)

	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		path, _, _ := strings.Cut(raw, "?")
		if repo, ok := throughGit(path); ok {
			return repo
		}

		return strings.TrimSuffix(raw, "/")
	}

	if repo, ok := throughGit(u.Path); ok {
		u.Path, u.RawPath, u.RawQuery, u.ForceQuery, u.Fragment = repo, "", "", false, ""

		return u.String()
	}

	host := strings.ToLower(u.Host)
	path := strings.Trim(u.Path, "/")
	// GitHub and GitLab keys are scheme://host/owner/repo.
	if host == "github.com" || host == "gitlab.com" {
		owner, rest, _ := strings.Cut(path, "/")
		repo, _, _ := strings.Cut(rest, "/")

		path = ""
		if repo != "" {
			path = owner + "/" + repo
		}
	}

	if path == "" {
		return u.Scheme + "://" + host
	}

	return u.Scheme + "://" + host + "/" + path
}

// throughGit returns path up to the end of its first segment that ends in ".git", and
// false when no segment does.
func throughGit(path string) (string, bool) {
	end := 0
	for seg := range strings.SplitSeq(path, "/") {
		end += len(seg)
		if strings.HasSuffix(seg, ".git") {
			return path[:end], true
		}

		end++ // the slash after seg
	}

	return "", false
}

// SanitizeURL returns rawURL with any password replaced by xxxxx, for safe logging.
func SanitizeURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}

	return u.Redacted()
}
