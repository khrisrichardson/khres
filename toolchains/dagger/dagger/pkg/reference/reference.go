// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package reference parses and writes cross-references: a citation in code, a
// comment or a document of a rule, a decision, an issue or other code, in one
// grammar a machine can read.
//
//	reference = kind ":" [ repository ] [ "//" path ] [ "#" anchor ] [ "@" stamp ]
//	kind      = "code" | "decision" | "rule" | "issue" | "upstream"
//	stamp     = "sha256:" 64 hex | 14 digits "-" 12 to 64 hex
//
// The repository is named, such as github.com/owner/name, or left out to mean
// the repository the reference is written in, so a reference to its own
// repository needs no rewrite when the repository moves; In names it. Two
// slashes end the repository and start the path inside it, as go-getter,
// Terraform and kustomize write a repository's subdirectory, since a
// repository's own path may have any number of segments.
//
// A decision is named, not numbered: its path is the record's name, the file
// name without its number or extension, so renumbering the records moves no
// reference to them.
//
// An anchor is a stable name: a Go identifier such as Type.Method, a heading's
// explicit id, or a rule's key. A line number or a section number moves when
// the text around it does, so neither is an anchor. An issue has no path, and
// its anchor is its tracker's stable id: a forge's number, or the slug of a
// tracker kept in files, though never one cut short with a trailing dot. An
// upstream issue is always another repository's, so it names the repository:
//
//	code:github.com/owner/name//pkg/tree#Files.Glob
//	decision://releases-are-cut-weekly-from-the-commits#decision
//	issue:github.com/owner/name#250
//	issue:#2026-12-14-cache-split
//	upstream:github.com/dagger/dagger#11072
//
// A stamp makes a reference live or evidence. A live reference ("this
// implements X") carries the digest of the node it cites, and a change to that
// node makes it stale. An evidence reference ("measured at Y") carries the time
// and commit it was made at, in the form of a Go pseudo-version's suffix, and is
// frozen. A reference with no stamp names its target alone; tooling writes the
// stamp, never a person.
package reference

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Kind is what a reference cites.
type Kind string

// The kinds of reference.
const (
	// Code is a Go package, file or declaration.
	Code Kind = "code"
	// Decision is a decision record or a section of one.
	Decision Kind = "decision"
	// Rule is a rule of a checker's configuration, such as a linter's.
	Rule Kind = "rule"
	// Issue is an issue of a repository's own tracker.
	Issue Kind = "issue"
	// Upstream is an issue of another project's tracker.
	Upstream Kind = "upstream"
)

// known reports whether k is one of the kinds above.
func (k Kind) known() bool {
	switch k {
	case Code, Decision, Rule, Issue, Upstream:
		return true
	}

	return false
}

// tracked reports whether k cites an issue, which a number names and no path
// holds.
func (k Kind) tracked() bool { return k == Issue || k == Upstream }

// Reference is one cross-reference.
type Reference struct {
	// Kind is what it cites.
	Kind Kind
	// Repository is the repository the target lives in, such as
	// github.com/owner/name, or "" for the one the reference is written in.
	Repository string
	// Path is the slash-separated path of the target inside Repository, or ""
	// for an issue.
	Path string
	// Anchor names the node at Path, or the issue's id, or "" for the whole
	// of Path.
	Anchor string
	// Stamp makes the reference live or evidence, or is zero for neither.
	Stamp Stamp
}

// Stamp is what a reference was checked against: a digest, or a time and a
// commit. At most one of Digest and Commit is set.
type Stamp struct {
	// Digest is the hex SHA-256 of the node a live reference cites.
	Digest string
	// Time and Commit are when and at which commit an evidence reference was
	// made.
	Time   time.Time
	Commit string
}

// Live reports whether r is live: stamped with its target's digest.
func (r *Reference) Live() bool { return r.Stamp.Digest != "" }

// Evidence reports whether r is evidence: stamped with a time and a commit.
func (r *Reference) Evidence() bool { return r.Stamp.Commit != "" }

// Lengths and forms the grammar fixes.
const (
	digestPrefix = "sha256:"
	digestLength = 64
	timeLayout   = "20060102150405"
	commitMin    = 12
	commitMax    = 64
)

var (
	segment  = regexp.MustCompile(`^[A-Za-z0-9._~+-]+$`)
	host     = regexp.MustCompile(`^[a-z\d-]+(\.[a-z\d-]+)+(:\d+)?$`)
	anchor   = regexp.MustCompile(`^[A-Za-z_][\w.-]*$`)
	number   = regexp.MustCompile(`^[1-9]\d*$`)
	slug     = regexp.MustCompile(`^[A-Za-z\d][\w.-]*$`)
	lineLike = regexp.MustCompile(`^L\d+(-L?\d+)?$`)
	record   = regexp.MustCompile(`^[a-z][a-z\d]*(-[a-z\d]+)*$`)
	hex      = regexp.MustCompile(`^[\da-f]+$`)
	digits   = regexp.MustCompile(`^\d+$`)
)

// Parse returns the reference s writes, or an error naming what of s breaks the
// grammar.
func Parse(s string) (Reference, error) {
	r, err := read(s)
	if err != nil {
		return Reference{}, fmt.Errorf("reference %q: %w", s, err)
	}

	return r, nil
}

// read splits s at the separators the grammar names, and refuses a separator
// with nothing after it, since String would drop it.
func read(s string) (Reference, error) {
	var r Reference

	kind, rest, ok := strings.Cut(s, ":")
	if !ok {
		return r, errors.New("no kind")
	}

	r.Kind = Kind(kind)
	if !r.Kind.known() {
		return r, fmt.Errorf("unknown kind %q", kind)
	}

	rest, stamp, stamped := strings.Cut(rest, "@")
	if stamped {
		parsed, err := parseStamp(stamp)
		if err != nil {
			return r, err
		}

		r.Stamp = parsed
	}

	rest, r.Anchor, ok = strings.Cut(rest, "#")
	if ok && r.Anchor == "" {
		return r, errors.New("empty anchor after #")
	}

	r.Repository, r.Path, ok = strings.Cut(rest, "//")
	if ok && r.Path == "" {
		return r, errors.New("empty path after //")
	}

	if err := r.validate(); err != nil {
		return r, err
	}

	return r, nil
}

// parseStamp reads a stamp: sha256:<hex>, or <time>-<commit>.
func parseStamp(s string) (Stamp, error) {
	if digest, ok := strings.CutPrefix(s, digestPrefix); ok {
		if len(digest) != digestLength || !hex.MatchString(digest) {
			return Stamp{}, fmt.Errorf("stamp %q: want %s and %d lower-case hex digits",
				s, digestPrefix, digestLength)
		}

		return Stamp{Digest: digest}, nil
	}

	when, commit, ok := strings.Cut(s, "-")
	if !ok || len(when) != len(timeLayout) || !digits.MatchString(when) ||
		len(commit) < commitMin || len(commit) > commitMax || !hex.MatchString(commit) {
		return Stamp{}, fmt.Errorf("stamp %q: want %s<hex> or <yyyymmddhhmmss>-<commit>", s, digestPrefix)
	}

	t, err := time.Parse(timeLayout, when)
	if err != nil {
		return Stamp{}, fmt.Errorf("stamp %q: %w", s, err)
	}

	return Stamp{Time: t, Commit: commit}, nil
}

// validate reports the first part of r the grammar refuses.
func (r *Reference) validate() error {
	if r.Repository != "" {
		if err := checkRepository(r.Repository); err != nil {
			return err
		}
	}

	if r.Kind.tracked() {
		return r.validateIssue()
	}

	if r.Path == "" {
		return fmt.Errorf("a %s reference needs a path after //", r.Kind)
	}

	if err := segments(strings.Split(r.Path, "/")); err != nil {
		return fmt.Errorf("path %q: %w", r.Path, err)
	}

	if r.Kind == Decision && !record.MatchString(r.Path) {
		return fmt.Errorf("decision %q: want the record's name, such as %s, not its file or number",
			r.Path, "the-build-is-dagger-modules")
	}

	if r.Anchor != "" && (!anchor.MatchString(r.Anchor) || lineLike.MatchString(r.Anchor)) {
		return fmt.Errorf("anchor %q: want a stable name, not a number or a line", r.Anchor)
	}

	return nil
}

// checkRepository reports what of name, a repository, the grammar refuses: no
// host, no path after it, or a segment a reference can't carry.
func checkRepository(name string) error {
	parts := strings.Split(name, "/")
	if !host.MatchString(parts[0]) || len(parts) < 2 {
		return fmt.Errorf("repository %q: want a host and a path, such as github.com/owner/name",
			name)
	}

	if err := segments(parts[1:]); err != nil {
		return fmt.Errorf("repository %q: %w", name, err)
	}

	return nil
}

// validateIssue reports what of r, a reference to an issue, the grammar
// refuses: a path, an upstream issue in no named repository, an anchor that is
// not a stable id, or a digest, since an issue is not a node with content to
// digest.
func (r *Reference) validateIssue() error {
	switch {
	case r.Path != "":
		return fmt.Errorf("a %s reference has no path", r.Kind)
	case r.Kind == Upstream && r.Repository == "":
		return errors.New("an upstream reference names its repository")
	case !identifier(r.Anchor):
		return fmt.Errorf("anchor %q: want the issue's number or whole slug after #", r.Anchor)
	case r.Live():
		return fmt.Errorf("a %s reference can't be live: an issue has no digest", r.Kind)
	}

	return nil
}

// identifier reports whether id is an issue's stable id: a number with no
// leading zero, or a slug that a trailing dot doesn't mark as cut short.
func identifier(id string) bool {
	if digits.MatchString(id) {
		return number.MatchString(id)
	}

	return slug.MatchString(id) && !strings.HasSuffix(id, ".")
}

// In returns r in the named repository: r itself if it names one, or r with
// repository as its Repository if it is written relative to its own.
func (r *Reference) In(repository string) Reference {
	in := *r
	if in.Repository == "" {
		in.Repository = repository
	}

	return in
}

// segments reports the first of parts that is not a path segment: empty, ".",
// "..", or holding a character a reference can't carry.
func segments(parts []string) error {
	for _, p := range parts {
		if p == "." || p == ".." || !segment.MatchString(p) {
			return fmt.Errorf("segment %q", p)
		}
	}

	return nil
}

// String writes r in the grammar, so Parse(r.String()) is r.
func (r *Reference) String() string {
	var b strings.Builder

	b.WriteString(string(r.Kind))
	b.WriteString(":")
	b.WriteString(r.Repository)

	if r.Path != "" {
		b.WriteString("//")
		b.WriteString(r.Path)
	}

	if r.Anchor != "" {
		b.WriteString("#")
		b.WriteString(r.Anchor)
	}

	switch {
	case r.Live():
		b.WriteString("@" + digestPrefix + r.Stamp.Digest)
	case r.Evidence():
		b.WriteString("@" + r.Stamp.Time.UTC().Format(timeLayout) + "-" + r.Stamp.Commit)
	}

	return b.String()
}

// inside are the characters that, just before a kind, put it inside a longer
// word, such as a URL's path, rather than starting a reference.
const inside = "/.:-@#"

// candidate is the shape of a reference in running text: a kind, a colon, and
// what may follow one up to the next space or closing punctuation.
var candidate = regexp.MustCompile(
	`\b(?:code|decision|rule|issue|upstream):[^\s()<>\[\]{}"'` + "`" + `,;]+`)

// Found is a reference found in text, and where.
type Found struct {
	Reference

	// Offset is the byte offset in the text where it starts.
	Offset int
}

// Find returns every reference in text, in order, and an error for each
// candidate that looks like one but breaks the grammar, so a typo in a
// reference fails rather than passing unread. A kind inside a longer word, as
// in a URL's path, starts no reference, and a trailing full stop, as at the end
// of a sentence, ends one. A reference written relative to its own repository
// is returned as written; In names the repository.
func Find(text string) ([]Found, []error) {
	locations := candidate.FindAllStringIndex(text, -1)
	found := make([]Found, 0, len(locations))
	errs := make([]error, 0)

	for _, loc := range locations {
		if loc[0] > 0 && strings.ContainsRune(inside, rune(text[loc[0]-1])) {
			continue
		}

		s := strings.TrimRight(text[loc[0]:loc[1]], ".")

		r, err := Parse(s)
		if err != nil {
			errs = append(errs, fmt.Errorf("offset %d: %w", loc[0], err))

			continue
		}

		found = append(found, Found{Reference: r, Offset: loc[0]})
	}

	return found, errs
}
