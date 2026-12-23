// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/reference"
)

// Trailer is one of a commit message's trailers, as git reads it: a key, such
// as Signed-off-by, and its value.
type Trailer struct {
	Key   string
	Value string
}

// The trailer keys a commit may carry, as this package writes them. Git
// compares keys without regard to case, and so does this package.
const (
	// SignedOffBy certifies the Developer Certificate of Origin for a commit.
	SignedOffBy = "Signed-off-by"
	// CoAuthoredBy names another author of a commit.
	CoAuthoredBy = "Co-Authored-By"
	// Refs names an issue a commit refers to, as GitHub writes one: #276, or
	// owner/name#276 for another repository's. It is the key the Conventional
	// Commits specification's own example gives.
	Refs = "Refs"
	// DecisionReason says, in prose, why a commit changes a decision. The
	// message's body says it as well; the key is read for the commits that
	// still carry it.
	DecisionReason = "Decision-Reason"
	// Link names an issue of the repository's own tracker, as Refs does, and is
	// read for the commits that still carry it.
	Link = "Link"
)

// claims are the keys that claim an issue, which GitHub documents as closing
// keywords: a commit carrying one closes the issue it names, written as Refs
// writes it.
var claims = []string{
	"Close", "Closes", "Closed", "Fix", "Fixes", "Fixed", "Resolve", "Resolves", "Resolved",
}

// Keys returns every trailer key a commit may carry.
func Keys() []string {
	return append([]string{SignedOffBy, CoAuthoredBy, Refs, DecisionReason, Link}, claims...)
}

// canonical returns the key that key names, compared without regard to case,
// and false for a key outside Keys.
func canonical(key string) (string, bool) {
	for _, k := range Keys() {
		if strings.EqualFold(k, key) {
			return k, true
		}
	}

	return "", false
}

// githubIssue is an issue as GitHub writes and links one: #276, or
// owner/name#276 for another repository's.
var githubIssue = regexp.MustCompile(`^([A-Za-z\d-]+/[\w.-]+)?#[1-9]\d*$`)

// identity is the form git writes a person in: a name, a space and an address
// in angle brackets, neither holding an angle bracket.
var identity = regexp.MustCompile(`^[^<>\n]*[^<>\s] <[^<>\s]+@[^<>\s]+>$`)

// parsedLine is a line git interpret-trailers --parse prints: a key, a colon
// and the value.
var parsedLine = regexp.MustCompile(`^([A-Za-z0-9-]+): ?(.*)$`)

// trailerShaped is a line that looks like a trailer: a key of letters, digits
// and hyphens, then a colon.
var trailerShaped = regexp.MustCompile(`^([A-Za-z0-9-]+):\s*(.*)$`)

// ParseTrailers returns the trailers in parsed, the output of git
// interpret-trailers --parse for a message: one trailer a line, its key, a colon
// and its value.
func ParseTrailers(parsed string) ([]Trailer, error) {
	var trailers []Trailer

	for line := range strings.SplitSeq(strings.TrimRight(parsed, "\n"), "\n") {
		if line == "" {
			continue
		}

		m := parsedLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("git printed %q, not a trailer", line)
		}

		trailers = append(trailers, Trailer{Key: m[1], Value: strings.TrimSpace(m[2])})
	}

	return trailers, nil
}

// CheckTrailers returns an error unless the trailers git reads from message
// meet the grammar: each has one of the Keys; a Signed-off-by or Co-Authored-By
// names a person as Name <address>; a Refs or a claim names an issue as GitHub
// writes one, and a Link one of the repository's own tracker; and a
// Decision-Reason says something. A line of message shaped like one of the Keys
// must be one git reads, since a trailer git does not read is one nothing else
// reads either: git reads trailers only from a message's last paragraph.
func CheckTrailers(message string, trailers []Trailer) error {
	var errs []error

	for _, t := range trailers {
		if err := checkTrailer(t); err != nil {
			errs = append(errs, err)
		}
	}

	errs = append(errs, unread(message, trailers)...)

	return errors.Join(errs...)
}

// checkTrailer returns an error unless t has one of the Keys and a value its
// key admits.
func checkTrailer(t Trailer) error {
	key, ok := canonical(t.Key)
	if !ok {
		return fmt.Errorf("trailer %q: the key is not one of %s", t.Key+": "+t.Value,
			strings.Join(Keys(), ", "))
	}

	switch key {
	case SignedOffBy, CoAuthoredBy:
		if !identity.MatchString(t.Value) {
			return fmt.Errorf("trailer %q: the value is not Name <address>", t.Key+": "+t.Value)
		}
	case DecisionReason:
		if t.Value == "" {
			return fmt.Errorf("trailer %q says no reason", t.Key+":")
		}
	case Link:
		return issueOf(t, true)
	default:
		return issueOf(t, false)
	}

	return nil
}

// issueOf returns an error unless t's value names an issue, of the
// repository's own tracker when own is true: as GitHub writes one, or as the
// issue reference older commits carry, such as issue:#276.
func issueOf(t Trailer, own bool) error {
	var elsewhere bool

	if m := githubIssue.FindStringSubmatch(t.Value); m != nil {
		elsewhere = m[1] != ""
	} else {
		r, err := reference.Parse(t.Value)
		if err != nil || r.Kind != reference.Issue {
			return fmt.Errorf("trailer %q names no issue: write it as #276, or as "+
				"owner/name#276 for another repository's", t.Key+": "+t.Value)
		}

		elsewhere = r.Repository != ""
	}

	if own && elsewhere {
		return fmt.Errorf("trailer %q names another repository's issue, not one of this "+
			"repository's, such as #276", t.Key+": "+t.Value)
	}

	return nil
}

// unread returns an error for each line of message shaped like a trailer with
// one of the Keys that git does not read as one. It matches lines from the
// last, where git reads trailers, so a line repeated earlier is the one
// reported.
func unread(message string, trailers []Trailer) []error {
	read := make([]bool, len(trailers))

	var errs []error

	_, body, _ := strings.Cut(message, "\n")
	lines := strings.Split(body, "\n")

	for _, line := range slices.Backward(lines) {
		m := trailerShaped.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		if _, ok := canonical(m[1]); !ok {
			continue
		}

		if !readOnce(m[1], strings.TrimSpace(m[2]), trailers, read) {
			errs = append(errs, fmt.Errorf("line %q is shaped as a trailer, but git does not "+
				"read it as one: put trailers in the message's last paragraph, and nothing "+
				"else there", line))
		}
	}

	slices.Reverse(errs)

	return errs
}

// readOnce reports whether a trailer of trailers not yet marked in read has key
// and a value that starts with value, as git joins a value continued on the
// lines after it, and marks the last that does. Lines are matched from the
// last, so the last trailer is the one a line pairs with: matched from the
// first, a line Closes: #1 would take the trailer Closes: #12 of
// a line before it, and leave that line unread.
func readOnce(key, value string, trailers []Trailer, read []bool) bool {
	for i, t := range slices.Backward(trailers) {
		if !read[i] && strings.EqualFold(t.Key, key) && strings.HasPrefix(t.Value, value) {
			read[i] = true

			return true
		}
	}

	return false
}

// CheckDecisionReason returns an error unless message, whose trailers git reads
// as trailers, says why it changes a decision: a body in prose, and at least one
// trailer naming the issue of the repository's own tracker where it was decided,
// a Refs or a claim. A record holds a decision as it is, so the commit that
// changes it is where its reason is kept.
func CheckDecisionReason(message string, trailers []Trailer) error {
	var decided bool

	reason := prose(message)

	for _, t := range trailers {
		switch key, _ := canonical(t.Key); key {
		case DecisionReason:
			reason = reason || t.Value != ""
		case Refs, Link:
			decided = decided || issueOf(t, true) == nil
		default:
			decided = decided || slices.Contains(claims, key) && issueOf(t, true) == nil
		}
	}

	var errs []error

	if !reason {
		errs = append(errs, errors.New("its message has no body saying why"))
	}

	if !decided {
		errs = append(errs, fmt.Errorf("no trailer names the issue it was decided in, such "+
			"as %s: #276", Refs))
	}

	return errors.Join(errs...)
}

// prose reports whether message has a body with a line that is neither blank
// nor shaped as a trailer with one of the Keys.
func prose(message string) bool {
	_, body, _ := strings.Cut(message, "\n")

	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}

		m := trailerShaped.FindStringSubmatch(line)
		if m == nil {
			return true
		}

		if _, ok := canonical(m[1]); !ok {
			return true
		}
	}

	return false
}
