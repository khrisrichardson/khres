// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// MarkedPatterns are what Mismarked reads: the YAML and Go files, any of which
// may hold a marked pin, and the .krmignore.
var MarkedPatterns = slices.Concat(Patterns, []string{"**/*.go"})

// A Mismark is a file whose pins' markers are wrong, and what is wrong.
type Mismark struct {
	File, Message string
}

// Mismarked returns the files of source that hold a pin's marker or setter, but
// those .krmignore lists and Go's tests, and what is wrong with the markers
// of each: one that cannot be read, one that names another package than its
// line's setter, and a pin that has none, whose setter names a source or whose
// value a digest fixes.
func Mismarked(
	ctx context.Context, source tree.Tree,
) (examined []string, found []Mismark, err error) {
	ignore, err := krmIgnore(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	either := marker.Key.Search() + "|" + setters.Default.Search()

	matches, err := source.Search(ctx, either, MarkedPatterns)
	if err != nil {
		return nil, nil, fmt.Errorf("find pins: %w", err)
	}

	for _, m := range matches {
		if slices.Contains(examined, m.File) || ignore.Ignored(m.File) ||
			strings.HasSuffix(m.File, "_test.go") {
			continue
		}

		contents, err := source.Contents(ctx, m.File)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", m.File, err)
		}

		examined = append(examined, m.File)

		for _, message := range wrongMarks(m.File, contents) {
			found = append(found, Mismark{File: m.File, Message: message})
		}
	}

	return examined, found, nil
}

// wrongMarks returns what is wrong with the pins of file, whose text is
// contents: a marker that cannot be read, or, of a YAML file, each line whose
// marker and setter do not name one source.
func wrongMarks(file, contents string) []string {
	marked, err := marker.Read(file, contents)
	if err != nil {
		return []string{err.Error()}
	}

	if strings.HasSuffix(file, ".go") {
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

// disagreement returns how purl, the canonical purl of a line's marker, or
// empty when it has none, differs from what set, the setters of the line,
// name, and nothing when each names the package purl does. A setter that names
// a file names no package itself, so of its value only whether it has a marker
// is judged: it has one when a digest fixes it, as an image's or an archive's
// does, and none when it is a fact alone. Which package is for whatever derives
// it from the file to say.
func disagreement(set []Pin, purl string) string {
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

		if purl == "" {
			return fmt.Sprintf("${%s} has no marker beside it: want %s", setter,
				marker.Key.Comment(want))
		}

		if canonical, err := marker.Canonical(want); err != nil || canonical != purl {
			return fmt.Sprintf("the marker names %q and ${%s} another package: want %s", purl, setter,
				marker.Key.Comment(want))
		}
	}

	return ""
}
