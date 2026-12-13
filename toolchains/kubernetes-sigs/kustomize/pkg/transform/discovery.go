// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/setters"
)

// DefaultDiscoveryRegex matches a ${url} setter comment, capturing the URL with an optional
// scheme but without any OCI tag (:), digest (@) or query (?) suffix.
var DefaultDiscoveryRegex = regexp.MustCompile(
	`\$\{((?:[a-z0-9]+://)?[^?#:@}]+)(?::[^}]+|@[^}]+|\?[^}]+)?\}`,
)

// Discovery finds source URLs in the setter comments of YAML nodes.
type Discovery struct {
	// HostRegex identifies valid source URLs (e.g. github.com|gitlab.com).
	HostRegex *regexp.Regexp

	// SetterRegex defines the comment pattern to look for.
	SetterRegex *regexp.Regexp

	// Bound reports whether a setter, the text between its braces, belongs to an
	// explicit Transformer, so discovery leaves it to that Transformer. Nil binds
	// none.
	Bound func(setter string) bool
}

// HostAlternation returns hosts as a regular expression alternation, each matched
// literally, for a transformer's setter patterns to name the hosts it reads.
func HostAlternation(hosts []string) string {
	quoted := make([]string, len(hosts))
	for i, h := range hosts {
		quoted[i] = regexp.QuoteMeta(h)
	}

	return strings.Join(quoted, "|")
}

// NewDiscovery returns a Discovery that accepts URLs on the given hosts (literal names, not
// patterns; none means any host), matching comments with signatureRegex, or with
// DefaultDiscoveryRegex when it is nil.
func NewDiscovery(hosts []string, signatureRegex *regexp.Regexp) *Discovery {
	// The host must be the whole authority, compared without case: anchored at the start and
	// ended by a path, a port or the end of the URL, so "github.com.evil.example" is not
	// "github.com". With no hosts, every host is allowed.
	hostPattern := `^`
	if len(hosts) > 0 {
		hostPattern = `(?i)^(?:[a-z0-9]+://)?(?:www\.)?(?:` + HostAlternation(hosts) + `)(?:[/:]|$)`
	}

	finalSignature := DefaultDiscoveryRegex
	if signatureRegex != nil {
		finalSignature = signatureRegex
	}

	return &Discovery{
		HostRegex:   regexp.MustCompile(hostPattern),
		SetterRegex: finalSignature,
	}
}

// ScanAST returns the URLs on allowed hosts found in the comments of node and its descendants.
func (d *Discovery) ScanAST(node *yaml.Node) []string {
	var urls []string

	setters.Walk(node, func(n *yaml.Node) {
		for _, c := range []string{n.HeadComment, n.LineComment, n.FootComment} {
			urls = append(urls, d.extractURLs(c)...)
		}
	})

	return urls
}

// extractURLs returns the URL each setter of comment names on an allowed host,
// leaving out the setters Bound gives to an explicit Transformer.
func (d *Discovery) extractURLs(comment string) []string {
	var urls []string

	for _, m := range d.SetterRegex.FindAllStringSubmatch(comment, -1) {
		if len(m) < 2 {
			continue
		}

		if d.Bound != nil && slices.ContainsFunc(setters.Names(m[0]), d.Bound) {
			continue
		}
		// Capture group 1 is the URL.
		if url := strings.TrimSpace(m[1]); d.HostRegex.MatchString(url) {
			urls = append(urls, url)
		}
	}

	return urls
}
