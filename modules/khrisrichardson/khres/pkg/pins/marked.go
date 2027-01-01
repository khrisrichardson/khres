// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// MarkedPatterns are what Mismarked, Marked, MarkedAlone and Markers read: the YAML, Go,
// TOML and HCL files, the shell scripts, the Dockerfiles and the units of systemd, any of
// which may hold a marked pin, and the .krmignore.
// What reads declarations takes a list and calls nothing, so a test holds this one to the files
// that marker.Read reads.
var MarkedPatterns = slices.Concat(Patterns, []string{
	"**/*.go", "**/*.toml", "**/*.sh", "**/*.bash",
	"**/Dockerfile", "**/Dockerfile.*", "**/*.Dockerfile", "**/*.dockerfile",
	"**/Containerfile", "**/Containerfile.*",
	"**/*.hcl", "**/*.tf", "**/*.tofu", "**/*.tfvars",
	"**/*.service", "**/*.container", "**/*.image", "**/*.build", "**/*.volume", "**/*.network",
	"**/*.pod", "**/*.kube", "**/*.service.d/*.conf", "**/*.container.d/*.conf",
})

// setsNothing reports whether no setter writes file, by its name: in any but YAML, a
// setter's text is prose.
func setsNothing(file string) bool {
	return !strings.HasSuffix(file, ".yaml") && !strings.HasSuffix(file, ".yml")
}

// holdsPin matches a pin's marker or setter.
var holdsPin = regexp.MustCompile(marker.Key.Search() + "|" + setters.Default.Search())

// A Mismark is a file whose pins' markers are wrong, and what is wrong.
type Mismark struct {
	File, Message string
}

// Mismarked returns the files of source that hold a pin, but those .krmignore
// lists and Go's tests, and what is wrong with the markers of each: one that
// cannot be read, one that names another package than its line's setter, and a
// pin that has none, whose setter names a source or whose value a digest or a
// full commit fixes. A value with neither a marker nor a setter is a pin when it
// is one marker.Unmarked returns, unless the .gitattributes of source marks its
// file linguist-generated: its generator copied it from a pin elsewhere. Each
// string of a GoFile is a pin, since the file holds nothing else, and nothing but
// its marker tells a version from any other string.
func Mismarked(
	ctx context.Context, source tree.Tree,
) (examined []string, found []Mismark, err error) {
	authored, err := attributes.AuthoredIn(ctx, source, MarkedPatterns...)
	if err != nil {
		return nil, nil, err
	}

	either := holdsPin.String() + "|" + marker.FixedSearch

	files, err := filesHolding(ctx, source, either, "**/"+GoFile)
	if err != nil {
		return nil, nil, err
	}

	err = eachFile(ctx, source, files, func(file, contents string) error {
		var wrong []string

		held := holdsPin.MatchString(contents)
		if held {
			wrong = wrongMarks(file, contents)
		}

		if slices.Contains(authored, file) {
			wrong = append(wrong, unmarked(file, contents, wrong)...)
		} else if !held {
			return nil
		}

		examined = append(examined, file)

		for _, message := range wrong {
			found = append(found, Mismark{File: file, Message: message})
		}

		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	return examined, found, nil
}

// MarkedAlone returns the pins of Marked that no setter names, as those of any file but YAML: those
// Read does not return.
func MarkedAlone(ctx context.Context, source tree.Tree) ([]marker.Pin, error) {
	var alone []marker.Pin

	err := eachMarked(ctx, source, func(file, contents string) error {
		of, err := marker.Read(file, contents)
		if err != nil {
			return err
		}

		lines := strings.Split(contents, "\n")

		for i := range of {
			if _, isSet := Parse(lines[of[i].Line-1]); !isSet || setsNothing(file) {
				alone = append(alone, of[i])
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return public(ctx, source, alone)
}

// public returns marked, pins of source, each that names a mirror as the public package that
// it has, by source's update policy.
func public(ctx context.Context, source tree.Tree, marked []marker.Pin) ([]marker.Pin, error) {
	stated, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("the mirrors that the pins name: %w", err)
	}

	return stated.Public(marked), nil
}

// Marked returns the marked pins of the files of source with a marker or a
// setter, by file and in the order each holds them. It fails where Mismarked
// finds something wrong with a line that has either, so it never returns the
// pins without one whose setter has no marker. A value with neither is for
// Mismarked alone to find.
//
// The Purl of a pin that names a mirror of a public registry, by source's update policy, is
// that of the public package, so what looks it up asks for that. Its Written names the mirror.
func Marked(ctx context.Context, source tree.Tree) ([]marker.Pin, error) {
	var (
		marked []marker.Pin
		wrong  []error
	)

	err := eachMarked(ctx, source, func(file, contents string) error {
		if messages := wrongMarks(file, contents); len(messages) > 0 {
			for _, message := range messages {
				wrong = append(wrong, errors.New(message))
			}

			return nil
		}

		of, err := marker.Read(file, contents)
		marked = append(marked, of...)

		return err
	})
	if err != nil {
		return nil, err
	}

	if len(wrong) > 0 {
		return nil, errors.Join(wrong...)
	}

	return public(ctx, source, marked)
}

// Markers returns the marked pins of the files Marked reads, as Marked does,
// of a tree that may hold pins with no marker, such as a release older than the
// markers: it leaves those out. A marker that cannot be read is an error.
func Markers(ctx context.Context, source tree.Tree) ([]marker.Pin, error) {
	var marked []marker.Pin

	err := eachMarked(ctx, source, func(file, contents string) error {
		of, err := marker.Read(file, contents)
		marked = append(marked, of...)

		return err
	})
	if err != nil {
		return nil, err
	}

	return public(ctx, source, marked)
}

// eachMarked calls visit with each file of source that holds a pin's marker or
// setter and its text, sorted by name, but those .krmignore lists and Go's
// tests.
func eachMarked(
	ctx context.Context, source tree.Tree, visit func(file, contents string) error,
) error {
	files, err := filesHolding(ctx, source, holdsPin.String())
	if err != nil {
		return err
	}

	return eachFile(ctx, source, files, visit)
}

// eachFile calls visit with each of files, files of source, and its text.
func eachFile(
	ctx context.Context, source tree.Tree, files []string, visit func(file, contents string) error,
) error {
	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		if err := visit(file, contents); err != nil {
			return err
		}
	}

	return nil
}

// filesHolding returns the files of source, sorted, that have a line search, a
// regular expression, matches, or that one of whole, include patterns, matches, but
// those .krmignore lists and Go's tests.
func filesHolding(
	ctx context.Context, source tree.Tree, search string, whole ...string,
) ([]string, error) {
	ignore, err := krmIgnore(ctx, source)
	if err != nil {
		return nil, err
	}

	matches, err := source.Search(ctx, search, MarkedPatterns)
	if err != nil {
		return nil, fmt.Errorf("find pins: %w", err)
	}

	var files []string

	if len(whole) > 0 {
		if files, err = source.Matching(ctx, whole); err != nil {
			return nil, fmt.Errorf("find the files that hold only pins: %w", err)
		}
	}

	for _, m := range matches {
		files = append(files, m.File)
	}

	files = slices.DeleteFunc(files, func(file string) bool {
		return ignore.Ignored(file) || strings.HasSuffix(file, "_test.go")
	})

	slices.Sort(files)

	return slices.Compact(files), nil
}

// wrongMarks returns what is wrong with the pins of file, whose text is
// contents: a marker that cannot be read, or, of a YAML file, each line whose
// marker and setter do not name one source.
func wrongMarks(file, contents string) []string {
	marked, err := marker.Read(file, contents)
	if err != nil {
		return []string{err.Error()}
	}

	if setsNothing(file) {
		return nil
	}

	purls := map[int]string{}
	for i := range marked {
		purls[marked[i].Line] = marked[i].Purl
	}

	var (
		wrong []string
		line  int
	)

	for text := range strings.Lines(contents) {
		line++

		set, ok := Parse(text)
		if !ok {
			// Prose, or a pin Read refuses.
			continue
		}

		if message := disagreement(set, purls[line]); message != "" {
			wrong = append(wrong, fmt.Sprintf("%s: line %d: %s", file, line, message))
		}
	}

	return wrong
}

// unmarked returns what is wrong with the values of file, whose text is contents,
// that marker.Unmarked returns, or of a GoFile marker.UnmarkedStrings, but on the
// lines that wrong, what wrongMarks says of the file, names already. A file whose
// marker cannot be read is left to what wrong says of it.
func unmarked(file, contents string, wrong []string) []string {
	read, why := marker.Unmarked, "is fixed by a digest or a commit, with no marker beside it"
	if path.Base(file) == GoFile {
		read, why = marker.UnmarkedStrings, "has no marker beside it, and "+GoFile+" holds only pins"
	}

	values, err := read(file, contents)
	if err != nil {
		if len(wrong) > 0 {
			return nil
		}

		return []string{err.Error()}
	}

	var found []string

	for _, value := range values {
		line := fmt.Sprintf("%s: line %d: ", file, value.Line)
		named := func(message string) bool { return strings.HasPrefix(message, line) }

		if slices.ContainsFunc(wrong, named) {
			continue
		}

		found = append(found, fmt.Sprintf("%s%q %s: want %s",
			line, value.Text, why, marker.Key.Comment("<purl>")))
	}

	return found
}

// disagreement returns how purl, the canonical purl of a line's marker, or
// empty when it has none, differs from what set, the setters of the line,
// name, and nothing when each names the package purl does. A setter that names
// a file names no package itself, so of its value only whether it has a marker
// is judged: it has one when a digest fixes it, as an image's or an archive's
// does, and none when it is a fact alone. Which package is for whatever derives
// it from the file to say. A version within a longer value is withinDisagreement's.
func disagreement(set []Pin, purl string) string {
	if message, isWithin := withinDisagreement(set, purl); isWithin {
		return message
	}

	for i := range set {
		setter := set[i].Setter
		if !NamesSource(setter) {
			_, _, err := SplitDigest(set[i].Value)

			switch fixed := err == nil; {
			case fixed && purl == "":
				return fmt.Sprintf("${%s} is in a value a digest fixes, with no marker beside it: want %s",
					setter, marker.Key.Comment("<purl>"))
			case !fixed && purl != "":
				return fmt.Sprintf("${%s} names no package, and the marker names %s", setter, purl)
			}

			continue
		}

		want, err := Purl(setter)
		if err != nil {
			return err.Error()
		}

		if want == "" {
			if purl != "" {
				return fmt.Sprintf("${%s} writes a file's name, which is no pin: remove %s", setter,
					marker.Key.Search())
			}

			continue
		}

		if message := otherThan(want, setter, purl); message != "" {
			return message
		}
	}

	return ""
}

// otherThan returns how purl, a line's marker or empty when it has none, differs
// from want, the purl of what setter writes there, and nothing when it does not.
func otherThan(want, setter, purl string) string {
	if purl == "" {
		return fmt.Sprintf("${%s} has no marker beside it: want %s", setter, marker.Key.Comment(want))
	}

	if canonical, err := marker.Canonical(want); err != nil || canonical != purl {
		return fmt.Sprintf("the marker names %q and ${%s} another package: want %s", purl, setter,
			marker.Key.Comment(want))
	}

	return ""
}

// withinDisagreement returns what disagreement does for a value that holds more
// than what set, its setters, write, one of which names a source, and false for
// any other value.
//
// An image reference pins the image, whatever source its tag follows, as an
// installer image follows its project's Git tags. It needs no marker where a
// file's setter writes part of its repository, since that part changes with the
// file. An address pins no package, so it has no marker unless a digest fixes it.
func withinDisagreement(set []Pin, purl string) (message string, isWithin bool) {
	i := slices.IndexFunc(set, func(p Pin) bool { return NamesSource(p.Setter) })
	if i < 0 {
		return "", false
	}

	setter, value := set[i].Setter, set[i].Value
	text, _, _ := strings.Cut(value, "@")
	_, _, unfixed := SplitDigest(value)
	isFixed := unfixed == nil

	if repository, ok := taggedImage(text); ok {
		if purl == "" && !isFixed && slices.ContainsFunc(set, func(p Pin) bool {
			return !NamesSource(p.Setter) && strings.Contains(repository, p.Pinned())
		}) {
			return "", true
		}

		want, err := Purl(repository)
		if err != nil {
			return err.Error(), true
		}

		return otherThan(want, setter, purl), true
	}

	if !strings.Contains(text, "//") {
		return "", false
	}

	switch {
	case purl == "" && isFixed:
		return fmt.Sprintf("${%s} is in a value a digest fixes, with no marker beside it: want %s",
			setter, marker.Key.Comment("<purl>")), true
	case purl != "":
		return fmt.Sprintf("${%s} writes a version within an address, which pins no package: remove %s",
			setter, marker.Key.Search()), true
	default:
		return "", true
	}
}

// taggedImage returns the repository of text, an image reference with its
// registry and a tag, as registry/repository:tag, and false for any other text.
func taggedImage(text string) (string, bool) {
	at := strings.LastIndex(text, ":")
	if at < 0 || strings.Contains(text, "//") {
		return "", false
	}

	repository := text[:at]

	return repository, NamesSource(repository)
}
