// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/moby/buildkit/frontend/dockerfile/command"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
)

// dockerfiles match the names of the files that are read as Dockerfiles.
var dockerfiles = []string{
	"Dockerfile", "Dockerfile.*", "*.Dockerfile", "*.dockerfile", "Containerfile", "Containerfile.*",
}

// isDockerfile reports whether file is a Dockerfile, by its name. What a build of one leaves
// out is listed beside it, in a file whose name starts with its own.
func isDockerfile(file string) bool {
	name := path.Base(file)

	return !strings.HasSuffix(name, ".dockerignore") &&
		slices.ContainsFunc(dockerfiles, func(pattern string) bool {
			matched, err := path.Match(pattern, name)

			return err == nil && matched
		})
}

// errAbove is why a marker of a Dockerfile, which has no comment at the end of a line, is
// refused.
var errAbove = errors.New("a pin's marker stands above no value of its own: write it on a line " +
	"of its own, right above the line of the one image, ARG or ENV it pins")

// fromFlag starts the flag of a COPY that names the image it copies from.
const fromFlag = "--from="

// readDockerfile returns the pins of contents, a Dockerfile.
func readDockerfile(contents string) ([]held, error) {
	comments, err := markersAlone(contents)
	if err != nil {
		return nil, err
	}

	values, err := dockerfileTexts(contents)
	if err != nil {
		return nil, err
	}

	pins := make([]held, 0, len(comments))

	for i := range comments {
		below := slices.DeleteFunc(slices.Clone(values), func(v text) bool {
			return v.start != comments[i].start+1
		})
		if len(below) != 1 || !below[0].plain || below[0].raw == "" {
			return nil, at(comments[i].start, errAbove)
		}

		pin, err := pinnedBy(contents, comments[i].raw, &below[0])
		if err != nil {
			return nil, at(comments[i].start, err)
		}

		pins = append(pins, pin)
	}

	return pins, nil
}

// markersAlone returns the lines of contents, a Dockerfile, that are a comment that starts
// with a marker. A marker on any other line is refused, but in a comment that says something
// before it, which is text.
func markersAlone(contents string) ([]text, error) {
	var (
		comments []text
		offset   int
	)

	for line := range strings.Lines(contents) {
		trimmed := strings.TrimSpace(line)
		comment := textOf(contents, offset+strings.Index(line, trimmed), trimmed)
		offset += len(line)

		if !strings.HasPrefix(trimmed, "#") {
			// Here a # starts no comment, but what follows it was meant as one.
			if len(Key.Marked("# "+trimmed)) > 0 {
				return nil, at(comment.start, errAbove)
			}

			continue
		}

		if len(Key.Marked(trimmed)) == 0 || !startsMarked(trimmed) {
			continue
		}

		if err := noSetter(trimmed, "a Dockerfile"); err != nil {
			return nil, at(comment.start, err)
		}

		comments = append(comments, comment)
	}

	return comments, nil
}

// dockerfileStrings returns the images that contents, a Dockerfile, names, and the values it
// gives its arguments and variables.
func dockerfileStrings(contents string) ([]Value, error) {
	texts, err := dockerfileTexts(contents)
	if err != nil {
		return nil, err
	}

	return plainValues(texts), nil
}

// dockerfileTexts returns what each FROM of contents, a Dockerfile, builds on, what each COPY
// copies from and what each ARG and ENV gives a name, in the order the file holds them.
func dockerfileTexts(contents string) ([]text, error) {
	read, err := parser.Parse(strings.NewReader(contents))
	if err != nil {
		var where *parser.LocationError
		if errors.As(err, &where) && len(where.Locations) > 0 && len(where.Locations[0]) > 0 {
			err = at(where.Locations[0][0].Start.Line, err)
		}

		return nil, fmt.Errorf("read the Dockerfile: %w", err)
	}

	var (
		values []text
		// stage is the name of the stage that the walk is in, if it has one.
		stage string
	)

	lines := strings.SplitAfter(contents, "\n")

	for _, instruction := range read.AST.Children {
		from := len(strings.Join(lines[:instruction.StartLine-1], ""))
		to := from + len(strings.Join(lines[instruction.StartLine-1:instruction.EndLine], ""))
		within := words{contents: contents, at: from, end: to}

		if _, ok := within.next(instruction.Value); !ok {
			continue
		}

		var found []given

		switch strings.ToLower(instruction.Value) {
		case command.From:
			stage, found = stageOf(instruction)
		case command.Copy:
			found = copied(instruction)
		case command.Arg:
			found = arguments(instruction)
		case command.Env:
			found = variables(instruction)
		}

		for _, g := range found {
			// A word that goes on in the line below stands nowhere as it is read.
			offset, ok := within.next(g.before + g.raw)
			if !ok {
				continue
			}

			value := textOf(contents, offset+len(g.before), g.raw)
			value.symbol = under(stage, g.symbol)
			value.value, value.plain = unquoted(g.raw)
			values = append(values, value)
		}
	}

	return values, nil
}

// given is a value of an instruction: what it is of, the text of its word before it, and its
// own, as written.
type given struct {
	symbol, before, raw string
}

// stageOf returns the name of the stage that from, a FROM, starts, which is empty when it
// gives none, and what the stage builds on.
func stageOf(from *parser.Node) (stage string, image []given) {
	if from.Next == nil {
		return "", nil
	}

	image = []given{{symbol: strings.ToUpper(command.From), raw: from.Next.Value}}

	if as := from.Next.Next; as != nil && as.Next != nil && strings.EqualFold(as.Value, "as") {
		stage = as.Next.Value
	}

	return stage, image
}

// copied returns the image or the stage that instruction, a COPY, copies from, if any.
func copied(instruction *parser.Node) []given {
	var from []given

	for _, flag := range instruction.Flags {
		if name, ok := strings.CutPrefix(flag, fromFlag); ok {
			from = append(from, given{
				symbol: strings.ToUpper(command.Copy), before: fromFlag, raw: name,
			})
		}
	}

	return from
}

// arguments returns the defaults that instruction, an ARG, gives.
func arguments(instruction *parser.Node) []given {
	var defaults []given

	for word := instruction.Next; word != nil; word = word.Next {
		if name, value, ok := strings.Cut(word.Value, "="); ok {
			defaults = append(defaults, given{symbol: name, before: name + "=", raw: value})
		}
	}

	return defaults
}

// variables returns the values that instruction, an ENV, gives. Each is a name, a value and
// what stands between them, which is nothing in the older form, ENV name value.
func variables(instruction *parser.Node) []given {
	var values []given

	for name := instruction.Next; name != nil && name.Next != nil && name.Next.Next != nil; {
		value, between := name.Next, name.Next.Next

		of := given{symbol: name.Value, raw: value.Value}
		if between.Value != "" {
			of.before = name.Value + between.Value
		}

		values = append(values, of)
		name = between.Next
	}

	return values
}

// words finds the words of an instruction, one after another, from the byte at of contents to
// the byte end.
type words struct {
	contents string
	at, end  int
}

// next returns the byte that the next word that is written starts at, and false when none is.
// A comment between the lines of the instruction holds no word of it.
func (w *words) next(word string) (int, bool) {
	for from := w.at; from <= w.end; {
		found := strings.Index(w.contents[from:w.end], word)
		if found < 0 {
			return 0, false
		}

		start := from + found
		before := w.contents[strings.LastIndex(w.contents[:start], "\n")+1 : start]
		after := w.contents[start+len(word) : w.end]

		starts := before == "" || strings.TrimRightFunc(before, unicode.IsSpace) != before
		ends := after == "" || strings.TrimLeftFunc(after, unicode.IsSpace) != after

		if starts && ends && !strings.HasPrefix(strings.TrimSpace(before), "#") {
			w.at = start + len(word)

			return start, true
		}

		from = start + 1
	}

	return 0, false
}

// unquoted returns the string that raw, a word of a Dockerfile, is, and false when the build
// expands a part of it, reads an escape in it or puts it together from several.
func unquoted(raw string) (string, bool) {
	value := raw

	for _, quote := range []string{`"`, "'"} {
		if len(raw) > 1 && strings.HasPrefix(raw, quote) && strings.HasSuffix(raw, quote) {
			value = raw[1 : len(raw)-1]
		}
	}

	return value, !strings.ContainsAny(value, "\"'$\\`")
}
