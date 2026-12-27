// SPDX-License-Identifier: MPL-2.0

// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// This file puts an image reference, and the pattern of a rule, in the form the
// pinned Talos Linux release matches them in. It ports
// internal/pkg/containers/image/imageref/imageref.go of
// https://github.com/siderolabs/talos, and like it is under the MPL-2.0. The
// mark in cosign-validate's talos.go names that file and the Talos release this
// one was last compared with.
//
// Talos parses a reference with github.com/distribution/reference, which this
// does by hand, as a reference here may also be the repository of a release,
// github.com/<owner>/<repo>, whose name may hold capitals that library refuses.
// So the whole of it is lower-cased, as GitHub tells no two repositories apart
// by case, where an image's repository has no capital to begin with. WellFormed
// refuses what Talos refuses.

package policy

import (
	pathpkg "path"
	"strings"
)

const (
	dockerHub = "docker.io"
	// defaultPort is the port a registry is reached on when a reference has none.
	defaultPort = "443"
	localhost   = "localhost"
)

// normalizeRef puts ref, without a tag or a digest, in the form Talos matches:
// lower-case, with an explicit registry, without the default port, and with
// Docker Hub as docker.io and its official images under library/.
func normalizeRef(ref string) string {
	ref = strings.ToLower(ref)

	domain, repo, ok := strings.Cut(ref, "/")
	if !ok || !explicitDomain(domain) {
		domain, repo = dockerHub, ref
	}

	domain = normalizeDomain(domain)
	if domain == dockerHub && !strings.Contains(repo, "/") {
		repo = "library/" + repo
	}

	return pathpkg.Join(domain, repo)
}

// normalizePattern puts a rule's pattern in the form normalizeRef returns:
// lower-case, with only its registry changed otherwise, so a pattern without a
// registry, such as library/nginx*, matches nothing.
func normalizePattern(pattern string) string {
	domain, repo, hasRepo := strings.Cut(strings.ToLower(pattern), "/")

	domain = normalizeDomainPattern(domain)
	if !hasRepo {
		return domain
	}

	return domain + "/" + repo
}

// normalizeDomainPattern normalizes a lower-case pattern of a registry. What is
// before its first glob is matched from the start of the reference, so Docker
// Hub's aliases are folded there, and a port behind the glob is normalized as a
// reference's is.
func normalizeDomainPattern(domain string) string {
	glob := strings.IndexByte(domain, '*')
	if glob < 0 {
		return normalizeDomain(domain)
	}

	// A port is all digits, so the glob is in the host.
	if host, port, ok := splitPort(domain); ok {
		domain = host

		if port = canonicalPort(port); port != defaultPort {
			domain += ":" + port
		}
	}

	return foldDockerHub(domain[:glob]) + domain[glob:]
}

// normalizeDomain returns the one spelling of a registry.
func normalizeDomain(domain string) string {
	domain = strings.ToLower(domain)

	host, port, ok := splitPort(domain)
	if !ok {
		return foldDockerHub(domain)
	}

	port = canonicalPort(port)

	// A host of a single label is a registry only by its port. Without it, the
	// host would be a namespace of Docker Hub.
	if port == defaultPort && explicitDomain(host) {
		return foldDockerHub(host)
	}

	return host + ":" + port
}

// foldDockerHub returns docker.io for each of its aliases.
func foldDockerHub(domain string) string {
	switch domain {
	case "index.docker.io", "registry-1.docker.io", "registry.hub.docker.com":
		return dockerHub
	default:
		return domain
	}
}

// splitPort splits a registry into its host and its port, and returns false
// when it has none. The last colon of an IPv6 address is within its brackets.
func splitPort(domain string) (host, port string, ok bool) {
	host, port, ok = strings.CutLast(domain, ":")
	if !ok || port == "" ||
		strings.ContainsFunc(port, func(r rune) bool { return r < '0' || r > '9' }) {
		return domain, "", false
	}

	return host, port, true
}

// canonicalPort returns port without its leading zeros.
func canonicalPort(port string) string {
	if port = strings.TrimLeft(port, "0"); port != "" {
		return port
	}

	return "0"
}

// explicitDomain reports whether the first component of a reference is a
// registry whatever its case.
func explicitDomain(domain string) bool {
	return strings.ContainsAny(domain, ".:") || domain == localhost
}
