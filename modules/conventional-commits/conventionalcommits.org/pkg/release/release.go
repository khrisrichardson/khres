// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package release holds the commit grammar: a Conventional Commits header, and
// trailers of the keys it knows, which conventionalcommits-org-validate holds
// every commit of this repository to. It decides from the commits since the
// last release whether another is due, its semantic version, and its notes. It
// reads no repository: its caller gives it the commits.
package release

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

// First is the version of the first release.
const First = "v0.1.0"

// Commit is a commit: its hash, its whole message and its author's name.
type Commit struct {
	SHA     string
	Message string
	Author  string
}

// Change is what a commit says it changes, read from its Conventional Commits
// header and body.
type Change struct {
	// SHA is the commit's hash.
	SHA string
	// Type is the header's type, such as feat or fix.
	Type string
	// Scope is the header's scope, or "" when it has none.
	Scope string
	// Description is the header after its colon.
	Description string
	// Summary is the body's first paragraph, joined onto one line, or "" when
	// the body has none but trailers.
	Summary string
	// Breaking is true for a header marked with ! or a BREAKING CHANGE footer.
	Breaking bool
	// Upgrade is what its BREAKING CHANGE footers say, each joined onto one
	// line, or "" when it has none: what broke, and what a user does about it.
	Upgrade string
}

// The types of change that move the version, besides a breaking change of any
// type.
const (
	feat = "feat"
	fix  = "fix"
	perf = "perf"
)

// header is a Conventional Commits header: a type, an optional scope in
// parentheses, an optional !, a colon and a description.
var header = regexp.MustCompile(`^([a-z]+)(?:\(([^()]+)\))?(!)?: (.+)$`)

// breakingFooter is a footer that marks a breaking change.
var breakingFooter = regexp.MustCompile(`(?m)^BREAKING[ -]CHANGE: `)

// trailer is a line of a message's trailers, such as Signed-off-by.
var trailer = regexp.MustCompile(`^[A-Za-z-]+: `)

// Parse returns the change c says it makes, and false for a commit whose
// header is not a Conventional Commits header.
func Parse(c Commit) (Change, bool) {
	head, body, _ := strings.Cut(strings.TrimSpace(c.Message), "\n")

	m := header.FindStringSubmatch(strings.TrimSpace(head))
	if m == nil {
		return Change{}, false
	}

	return Change{
		SHA:         c.SHA,
		Type:        m[1],
		Scope:       m[2],
		Description: m[4],
		Summary:     summary(body),
		Breaking:    m[3] == "!" || breakingFooter.MatchString(body),
		Upgrade:     upgrade(body),
	}, true
}

// upgrade returns the text of body's BREAKING CHANGE footers, in order, joined
// onto one line, or "" when it has none. A footer runs over the lines after it
// until a blank one, a trailer or another footer.
func upgrade(body string) string {
	var words []string

	within := false

	for line := range strings.SplitSeq(body, "\n") {
		if footer := breakingFooter.FindString(line); footer != "" {
			within = true
			line = line[len(footer):]
		} else if strings.TrimSpace(line) == "" || trailer.MatchString(line) {
			within = false
		}

		if within {
			words = append(words, strings.Fields(line)...)
		}
	}

	return strings.Join(words, " ")
}

// summary returns the first paragraph of body joined onto one line, or "" when
// that paragraph is trailers or a BREAKING CHANGE footer.
func summary(body string) string {
	for para := range strings.SplitSeq(strings.TrimSpace(body), "\n\n") {
		lines := strings.Split(strings.TrimSpace(para), "\n")
		if trailer.MatchString(lines[0]) || breakingFooter.MatchString(lines[0]) {
			return ""
		}

		return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	}

	return ""
}

// bump is how much a change moves the version.
type bump int

const (
	none bump = iota
	patch
	minor
	major
)

// bumpOf returns how much c moves the version: a breaking change the major
// version, a feature the minor, a fix or a performance change the patch, and
// anything else nothing.
func bumpOf(c *Change) bump {
	switch {
	case c.Breaking:
		return major
	case c.Type == feat:
		return minor
	case c.Type == fix || c.Type == perf:
		return patch
	}

	return none
}

// Next returns the version of the release that changes make after last, the
// newest release's version, or "" for none, and false when none of changes
// calls for a release. While the major version is 0, a breaking change moves
// the minor version, as semantic versioning allows before 1.0.0.
func Next(last string, changes []Change) (version string, due bool, err error) {
	b := none
	for i := range changes {
		b = max(b, bumpOf(&changes[i]))
	}

	if b == none {
		return "", false, nil
	}

	if last == "" {
		return First, true, nil
	}

	if !semver.IsValid(last) || semver.Prerelease(last) != "" || semver.Build(last) != "" {
		return "", false, fmt.Errorf("release: %q is not a release version", last)
	}

	var maj, mnr, pat int
	if _, err := fmt.Sscanf(semver.Canonical(last), "v%d.%d.%d", &maj, &mnr, &pat); err != nil {
		return "", false, fmt.Errorf("release: read %q: %w", last, err)
	}

	if b == major && maj == 0 {
		b = minor
	}

	if b == major {
		return fmt.Sprintf("v%d.0.0", maj+1), true, nil
	}

	if b == minor {
		return fmt.Sprintf("v%d.%d.0", maj, mnr+1), true, nil
	}

	return fmt.Sprintf("v%d.%d.%d", maj, mnr, pat+1), true, nil
}
