// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// section is one of the notes' sections: the changes it holds, and what one
// and several of them are called.
type section struct {
	title, one, many string
	has              func(Change) bool
}

// sections are the notes' sections, in order: a breaking change goes under the
// first, whatever its type.
var sections = []section{
	{"Breaking changes", "breaking change", "breaking changes", func(c Change) bool {
		return c.Breaking
	}},
	{"Features", "feature", "features", func(c Change) bool { return !c.Breaking && c.Type == feat }},
	{"Fixes", "fix", "fixes", func(c Change) bool { return !c.Breaking && c.Type == fix }},
	{"Performance", "performance change", "performance changes", func(c Change) bool {
		return !c.Breaking && c.Type == perf
	}},
}

// Notes returns the release notes of changes, newest first as a log lists them,
// and of the people who wrote them.
//
// A line of counts comes first, then a section for each kind of change that
// moves the version. Breaking changes are listed whole, each named by its
// scope and followed by its summary and what its footers tell a user who
// upgrades. Every other section is grouped by the
// Conventional Commits scope of its changes, the scopes with more changes
// first, each a collapsed <details> block under its scope and count; the
// changes with no scope follow the blocks, listed open. An entry gives its
// description and its commit, which GitHub links. Changes that move nothing,
// such as documentation, are left out. Contributors are listed by name, never
// by GitHub login, so that the notes mention nobody.
func Notes(changes []Change, contributors []string) string {
	var counts, parts []string

	for _, s := range sections {
		var in []Change

		for _, c := range changes {
			if s.has(c) {
				in = append(in, c)
			}
		}

		if len(in) == 0 {
			continue
		}

		counts = append(counts, count(len(in), s.one, s.many))
		if s.title == sections[0].title {
			parts = append(parts, "## "+s.title+"\n\n"+entries(in, true))

			continue
		}

		parts = append(parts, "## "+s.title+"\n\n"+byScope(in))
	}

	if len(parts) == 0 {
		return ""
	}

	notes := join(counts) + ".\n\n" + strings.Join(parts, "\n")

	if len(contributors) > 0 {
		names := make([]string, len(contributors))
		for i, name := range contributors {
			names[i] = "- " + escape(name)
		}

		notes += "\n## Contributors\n\n" + strings.Join(names, "\n") + "\n"
	}

	return notes
}

// byScope returns changes grouped by scope, each group a collapsed <details>
// block, the groups with more changes first and then by scope, and after them
// the changes with no scope, listed open.
func byScope(changes []Change) string {
	groups := map[string][]Change{}

	var unscoped []Change

	for _, c := range changes {
		if c.Scope == "" {
			unscoped = append(unscoped, c)

			continue
		}

		groups[c.Scope] = append(groups[c.Scope], c)
	}

	scopes := make([]string, 0, len(groups))
	for scope := range groups {
		scopes = append(scopes, scope)
	}

	slices.SortFunc(scopes, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(groups[b]), len(groups[a])), cmp.Compare(a, b))
	})

	blocks := make([]string, 0, len(scopes)+1)
	for _, scope := range scopes {
		blocks = append(blocks, fmt.Sprintf("<details><summary>%s (%d)</summary>\n\n%s\n</details>\n",
			scope, len(groups[scope]), entries(groups[scope], false)))
	}

	if len(unscoped) > 0 {
		blocks = append(blocks, entries(unscoped, false))
	}

	return strings.Join(blocks, "\n")
}

// entries returns one list entry per change. When whole is true, as for
// breaking changes, which are not grouped, each entry is named by its scope and
// followed by its summary and its upgrade advice; otherwise its group names its
// scope.
func entries(changes []Change, whole bool) string {
	var b strings.Builder

	for i, c := range changes {
		if i > 0 && whole {
			b.WriteString("\n")
		}

		b.WriteString("- ")

		if whole && c.Scope != "" {
			b.WriteString("**" + c.Scope + ":** ")
		}

		b.WriteString(escape(c.Description))

		if c.SHA != "" {
			b.WriteString(" " + c.SHA)
		}

		b.WriteString("\n")

		if !whole {
			continue
		}

		for _, text := range []string{c.Summary, c.Upgrade} {
			if text != "" {
				b.WriteString("\n  " + escape(text) + "\n")
			}
		}
	}

	return b.String()
}

// count returns n and what n of a thing are called.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return fmt.Sprintf("%d %s", n, many)
}

// join returns items joined as a sentence lists them.
func join(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}

	s := strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]

	return strings.ToUpper(s[:1]) + s[1:]
}

// mention is an @ that GitHub would read as mentioning the user or team after
// it: one at the start of a word, not in an email address or a path.
var mention = regexp.MustCompile(`(^|[^\w@/.-])@([A-Za-z0-9][\w-]*)`)

// escape returns s with each mention outside a code span put in one, so that
// GitHub links nobody and lists nobody as a contributor: a commit that names
// a JSON-LD @id is not about a user called id.
func escape(s string) string {
	parts := strings.Split(s, "`")
	for i := 0; i < len(parts); i += 2 {
		parts[i] = mention.ReplaceAllString(parts[i], "${1}`@${2}`")
	}

	return strings.Join(parts, "`")
}

// coAuthor is a Co-authored-by trailer, and the name it gives.
var coAuthor = regexp.MustCompile(`(?mi)^Co-authored-by: *([^<\n]*?) *<`)

// Contributors returns the names of the people who wrote commits, their
// authors and those their Co-authored-by trailers name, those with more
// commits first.
func Contributors(commits []Commit) []string {
	n := map[string]int{}

	for _, c := range commits {
		names := []string{strings.TrimSpace(c.Author)}
		for _, m := range coAuthor.FindAllStringSubmatch(c.Message, -1) {
			names = append(names, m[1])
		}

		for _, name := range names {
			if name != "" {
				n[name]++
			}
		}
	}

	names := make([]string, 0, len(n))
	for name := range n {
		names = append(names, name)
	}

	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(n[b], n[a]), cmp.Compare(a, b))
	})

	return names
}

// Plan returns the version and notes of the release commits make after last,
// the newest release's version, or "" for none, and false when no release is
// due. A commit whose header is not a Conventional Commits header, such as a
// merge, moves nothing and is left out of the notes, though its author is a
// contributor.
func Plan(last string, commits []Commit) (version, notes string, due bool, err error) {
	var changes []Change

	for _, c := range commits {
		if change, ok := Parse(c); ok {
			changes = append(changes, change)
		}
	}

	version, due, err = Next(last, changes)
	if err != nil || !due {
		return "", "", false, err
	}

	return version, Notes(changes, Contributors(commits)), true, nil
}
