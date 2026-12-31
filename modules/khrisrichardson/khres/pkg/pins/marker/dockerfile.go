// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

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

// errAboveImage is why a marker of a Dockerfile that stands above no value is refused.
var errAboveImage = errors.New("a pin's marker stands above no value of its own: write it on a " +
	"line of its own, right above the line of the one image, ARG or ENV it pins")

// fromFlag starts the flag of a COPY that names the image it copies from.
const fromFlag = "--from="

// readDockerfile returns the pins of contents, a Dockerfile.
func readDockerfile(contents string) ([]held, error) {
	values, err := dockerfileTexts(contents)
	if err != nil {
		return nil, err
	}

	return pinsAbove(contents, values, "#", "a Dockerfile", errAboveImage)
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
