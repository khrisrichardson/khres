// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package attributes reads which files a workspace's .gitattributes files mark
// generated: the ones a generator writes, whose stale check, not a formatter or
// linter, decides whether they are right. The same marks tell GitHub and GitLab
// to collapse them in reviews, so there is one list.
//
// A file is generated when linguist-generated, which GitHub reads, or
// gitlab-generated, which GitLab reads, is set or true for it, and neither is
// unset or false. What each is follows Git's rules, as git check-attr answers:
// for each attribute, the last entry that matches in the deepest file decides,
// and the root file may define macros. It reads only the files of the
// workspace, not a clone's info/attributes nor a machine's own.
//
// It rests on tree, git/pattern and the declaration model; its directory package reads a
// Dagger Directory the same way.
package attributes

import (
	"cmp"
	"context"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/pattern"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// generatedAttributes are the attributes that mark a file generated, each the
// one a forge reads.
var generatedAttributes = []string{"linguist-generated", "gitlab-generated"}

const (
	// blank are the characters that separate the words of an entry.
	blank = " \t\r\n"
	// macroPrefix starts an entry that defines a macro.
	macroPrefix = "[attr]"
	// longest is how long a line may be: Git ignores one as long or longer.
	longest = 2048
	// reads is how many files Read reads at a time.
	reads = 8
)

var (
	// quoted is a pattern in double quotes, with the escapes Git reads.
	quoted = regexp.MustCompile(`^"(?:[^"\\]|\\[abfnrtv"\\]|\\[0-3][0-7]{2})*"`)
	// attributeName is a name an attribute may have.
	attributeName = regexp.MustCompile(`^[A-Za-z0-9_.][-A-Za-z0-9_.]*$`)
)

// A value is what an entry makes an attribute.
type value int

const (
	// other is a value that marks nothing either way, or none, as !name.
	other value = iota
	// set is name alone, which also applies a macro.
	set
	// unset is -name.
	unset
	// yes is name=true.
	yes
	// no is name=false.
	no
)

// A state is one attribute of an entry.
type state struct {
	name  string
	value value
}

// An Entry is a line of a .gitattributes that gives attributes to the files
// its pattern matches.
type Entry struct {
	// Pattern is the pattern as the file writes it.
	Pattern string
	// Comment is the text of the comment lines right above it, or above the entries right
	// above it, a line each, with no blank line between.
	Comment string

	matches pattern.Pattern
	states  []state
}

// Matches reports whether e matches the file at name, a path from the
// directory e's file is in.
func (e *Entry) Matches(name string) bool {
	return e.matches.Matches(name)
}

// Rules are what a tree's .gitattributes files say of its files.
type Rules struct {
	// files hold each file's entries by its directory, deepest first.
	files  []file
	macros map[string][]state
}

// file is the entries of the .gitattributes in dir, which ends in a slash but
// at the root, where it is empty.
type file struct {
	dir     string
	entries []Entry
}

// Read returns the rules of the .gitattributes files of source, at any depth.
func Read(ctx context.Context, source tree.Tree) (*Rules, error) {
	names, err := source.Glob(ctx, model.AttributesFiles)
	if err != nil {
		return nil, err
	}

	names = slices.DeleteFunc(names, func(name string) bool { return strings.HasSuffix(name, "/") })
	contents := make([]string, len(names))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(reads)

	for i, name := range names {
		group.Go(func() (err error) {
			contents[i], err = source.Contents(ctx, name)

			return err
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	rules := &Rules{macros: map[string][]state{}}

	for i, name := range names {
		dir, _ := path.Split(name)
		entries, macros := parse(contents[i])
		rules.files = append(rules.files, file{dir: dir, entries: entries})

		if dir == "" {
			rules.macros = macros
		}
	}

	slices.SortStableFunc(rules.files, func(a, b file) int {
		return cmp.Compare(len(b.dir), len(a.dir))
	})

	return rules, nil
}

// Generated reports whether the rules mark the file at name generated.
func (r *Rules) Generated(name string) bool { return r.Marker(name) != nil }

// Marker returns the entry that marks the file at name generated, or nil when the rules don't
// mark it: of several, the one that Git goes by.
func (r *Rules) Marker(name string) *Entry {
	values := map[string]value{}

	var marker *Entry

	for i := range r.files {
		f := &r.files[i]

		relative, under := strings.CutPrefix(name, f.dir)
		if !under {
			continue
		}

		for j := range slices.Backward(f.entries) {
			if !f.entries[j].Matches(relative) {
				continue
			}

			fill(values, f.entries[j].states, r.macros)

			if marker == nil && generated(values) {
				marker = &f.entries[j]
			}
		}
	}

	if !generated(values) {
		return nil
	}

	return marker
}

// Marking returns the entries of attrs, the root .gitattributes, that mark
// what they match generated, alone.
func Marking(attrs string) []Entry {
	entries, macros := parse(attrs)

	return slices.DeleteFunc(entries, func(e Entry) bool {
		values := map[string]value{}
		fill(values, e.states, macros)

		return !generated(values)
	})
}

// fill gives values each of states whose attribute has none yet, the last
// first, and what a macro among them that is set defines.
func fill(values map[string]value, states []state, macros map[string][]state) {
	for _, s := range slices.Backward(states) {
		if _, decided := values[s.name]; decided {
			continue
		}

		values[s.name] = s.value

		if s.value == set {
			fill(values, macros[s.name], macros)
		}
	}
}

// generated reports whether values mark a file generated.
func generated(values map[string]value) bool {
	marked := false

	for _, name := range generatedAttributes {
		switch values[name] {
		case unset, no:
			return false
		case set, yes:
			marked = true
		case other:
		}
	}

	return marked
}

// parse returns the entries of a .gitattributes that match a file, and the
// macros it defines, which count in the root file alone. It leaves out what
// Git does: a line with an attribute whose name is not valid, one that is too
// long, and a pattern that is empty or starts with an exclamation mark.
func parse(contents string) (entries []Entry, macros map[string][]state) {
	macros = map[string][]state{}

	var above comment

	for line := range strings.SplitSeq(strings.TrimPrefix(contents, "\ufeff"), "\n") {
		text := strings.Trim(line, blank)
		if above.reads(text) {
			continue
		}

		if len(line) >= longest {
			continue
		}

		written, read, rest := cut(text)

		macro, defines := strings.CutPrefix(read, macroPrefix)
		if defines && macro == "" {
			macro, rest = cutWord(rest)
		}

		states, ok := parseStates(rest)
		if !ok {
			continue
		}

		if defines {
			if validName(macro) {
				macros[macro] = states
			}

			continue
		}

		if matches, ok := pattern.Compile(read); ok && read != "" && read[0] != '!' {
			entries = append(entries, Entry{
				Pattern: written, Comment: strings.Join(above.lines, "\n"), matches: matches, states: states,
			})
		}
	}

	return entries, macros
}

// comment is the comment above an entry: its lines, down to the first blank line.
type comment struct {
	lines []string
	// open is whether the last line read is one of them, so that another goes on with it.
	open bool
}

// reads reports whether text, a line, is blank or a comment, and has c hold the comment then.
func (c *comment) reads(text string) bool {
	switch {
	case text == "":
		*c = comment{}
	case text[0] != '#':
		c.open = false

		return false
	case c.open:
		c.lines = append(c.lines, strings.Trim(text[1:], blank))
	default:
		*c = comment{lines: []string{strings.Trim(text[1:], blank)}, open: true}
	}

	return true
}

// cut returns the pattern line starts with, as written and as read, and what
// follows it.
func cut(line string) (written, read, rest string) {
	if written = quoted.FindString(line); written != "" {
		if read, err := strconv.Unquote(written); err == nil {
			return written, read, line[len(written):]
		}
	}

	written, rest = cutWord(line)

	return written, written, rest
}

// cutWord returns the first word of text and what follows it.
func cutWord(text string) (word, rest string) {
	text = strings.TrimLeft(text, blank)
	if end := strings.IndexAny(text, blank); end >= 0 {
		return text[:end], text[end:]
	}

	return text, ""
}

// parseStates returns the attributes text lists, and whether each has a valid
// name.
func parseStates(text string) (states []state, ok bool) {
	for {
		var word string

		if word, text = cutWord(text); word == "" {
			return states, true
		}

		name, written, assigned := strings.Cut(word, "=")
		s := state{name: name, value: set}

		switch {
		case strings.HasPrefix(name, "-"):
			s = state{name: name[1:], value: unset}
		case strings.HasPrefix(name, "!"):
			s = state{name: name[1:], value: other}
		case assigned && written == "true":
			s.value = yes
		case assigned && written == "false":
			s.value = no
		case assigned:
			s.value = other
		}

		if !validName(s.name) {
			return nil, false
		}

		states = append(states, s)
	}
}

// validName reports whether an attribute may be named name: Git keeps the
// names that start with builtin_ for itself.
func validName(name string) bool {
	return attributeName.MatchString(name) && !strings.HasPrefix(name, "builtin_")
}

// AuthoredYAMLIn returns the YAML files of source that no generator writes:
// the .yaml files and then the .yml, each sorted, but those source's
// .gitattributes files mark generated.
func AuthoredYAMLIn(ctx context.Context, source tree.Tree) ([]string, error) {
	return AuthoredIn(ctx, source, model.YAMLFiles...)
}

// AuthoredIn returns the files of source that patterns match that no generator
// writes: those of each pattern in turn, each sorted, but those source's
// .gitattributes files mark generated.
func AuthoredIn(ctx context.Context, source tree.Tree, patterns ...string) ([]string, error) {
	rules, err := Read(ctx, source)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, pattern := range patterns {
		files, err := source.Glob(ctx, pattern)
		if err != nil {
			return nil, err
		}

		out = append(out, slices.DeleteFunc(files, rules.Generated)...)
	}

	return out, nil
}

// Pattern returns the .gitattributes pattern that matches, from the file's
// directory, what include, an include pattern, matches. An include pattern is
// anchored, as Git anchors only a pattern with a slash.
func Pattern(include string) string {
	if strings.Contains(include, "/") {
		return include
	}

	return "/" + include
}
