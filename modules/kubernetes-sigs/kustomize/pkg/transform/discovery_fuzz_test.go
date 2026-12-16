// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"regexp"
	"strings"
	"testing"
)

// schemeRe matches the scheme a setter URL may start with.
var schemeRe = regexp.MustCompile(`^[a-z0-9]+://`)

// FuzzDiscoveryHostAllowlist checks that a URL found in a setter comment is
// part of the comment, and that its host is on the allowlist: no lookalike
// such as github.com.evil.example or evil.example/github.com gets through.
func FuzzDiscoveryHostAllowlist(f *testing.F) {
	for _, comment := range []string{
		"kpt-set: ${https://github.com/example/repo.git}",
		"kpt-set: ${https://github.com.evil.example/x.git}",
		"kpt-set: ${https://evil.example/github.com/x.git}",
		"kpt-set: ${https://GitHub.com:443/x.git?ref/hash/short}",
		"kpt-set: ${github.com/x.git?semver/major.minor}",
		"kpt-set: ${https://www.github.com/x.git}",
		"kpt-set: ${https://github.com@evil.example/x}",
		"kpt-set: ${docker.io/alpine:tag@digest}",
		"kpt-set: ${}",
		"${${https://github.com/x}}",
	} {
		f.Add(comment)
	}

	d := NewDiscovery([]string{"github.com"}, nil)

	f.Fuzz(func(t *testing.T, comment string) {
		for _, url := range d.extractURLs(comment) {
			if !strings.Contains(comment, url) {
				t.Fatalf("%q: found %q, which is not in the comment", comment, url)
			}

			host := schemeRe.ReplaceAllString(strings.ToLower(url), "")

			host = strings.TrimPrefix(host, "www.")
			if i := strings.IndexAny(host, "/:"); i >= 0 {
				host = host[:i]
			}

			if host != "github.com" {
				t.Fatalf("%q: found %q, whose host %q is not allowed", comment, url, host)
			}
		}
	})
}
