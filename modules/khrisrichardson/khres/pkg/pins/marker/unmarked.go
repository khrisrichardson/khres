// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FixedSearch finds the lines that may hold what Unmarked returns, as a regular
// expression.
const FixedSearch = `@(sha256:[0-9a-f]{64}|sha1:[0-9a-f]{40}|[0-9a-f]{40})`

// fixed matches a value that says by itself that it is a pin: a name, a version
// or both at a digest, or a repository at a full commit.
var fixed = regexp.MustCompile(
	`^(?:[^\s@]+@(?:sha256:[0-9a-f]{64}|sha1:[0-9a-f]{40})|[^\s@]+/[^\s@]+@[0-9a-f]{40})$`)

// A Value is a string value of a file, and its line, from 1.
type Value struct {
	Line int
	Text string
}

// Unmarked returns the values of file, whose text is contents, that a digest or
// a full commit fixes and that have no marker, in the order it holds them:
// repository:tag@sha256:digest, version@sha256:digest, tag@sha1:commit and
// owner/repository@commit. The whole value is one of these; one inside a longer
// text, such as a script in YAML, is not found. A file that is neither YAML, Go, TOML, HCL, a
// shell script, a Dockerfile nor a unit of systemd, by its name, has none.
func Unmarked(file, contents string) ([]Value, error) {
	var (
		values []Value
		err    error
	)

	switch {
	case strings.HasSuffix(file, ".yaml"), strings.HasSuffix(file, ".yml"):
		values, err = yamlValues(contents)
	case strings.HasSuffix(file, ".go"):
		values, err = goStrings(contents)
	case strings.HasSuffix(file, ".toml"):
		values, err = tomlStrings(contents)
	case isShell(file):
		values, err = shellStrings(contents)
	case isDockerfile(file):
		values, err = dockerfileStrings(contents)
	case isHCL(file):
		values, err = hclStrings(contents)
	case isUnit(file):
		values, err = unitStrings(contents)
	}

	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	values, err = withoutMarker(file, contents, values)

	return slices.DeleteFunc(values, func(v Value) bool {
		return !fixed.MatchString(v.Text)
	}), err
}

// UnmarkedStrings returns the strings of file, a Go file whose text is contents,
// that are values and have no marker, whatever they hold, in the order it holds
// them. They are what is wrong with a file that holds only pins.
func UnmarkedStrings(file, contents string) ([]Value, error) {
	values, err := goStrings(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	return withoutMarker(file, contents, values)
}

// withoutMarker returns those of values, of file, whose text is contents, that have
// no marker.
func withoutMarker(file, contents string, values []Value) ([]Value, error) {
	marked, err := Read(file, contents)
	if err != nil {
		return nil, err
	}

	// Read refuses a marker on a line of several values, so a marked line holds
	// no other.
	return slices.DeleteFunc(values, func(v Value) bool {
		return slices.ContainsFunc(marked, func(p Pin) bool { return p.Line == v.Line })
	}), nil
}

// yamlValues returns the scalar values of contents, YAML of one document or
// several.
func yamlValues(contents string) ([]Value, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))

	var values []Value

	for {
		var doc yaml.Node

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return values, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read the YAML: %w", err)
		}

		values = appendScalars(values, &doc)
	}
}

// appendScalars appends to values each scalar at or under node but a mapping's
// keys.
func appendScalars(values []Value, node *yaml.Node) []Value {
	if node.Kind == yaml.ScalarNode {
		return append(values, Value{Line: node.Line, Text: node.Value})
	}

	for i, child := range node.Content {
		if node.Kind != yaml.MappingNode || i%2 == 1 {
			values = appendScalars(values, child)
		}
	}

	return values
}

// goStrings returns the string literals of contents, a Go file, that are values.
func goStrings(contents string) ([]Value, error) {
	set := token.NewFileSet()

	file, err := parser.ParseFile(set, "", contents, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}

	var values []Value

	for _, v := range goValues(set, file) {
		text, err := strconv.Unquote(v.literal.Value)
		if err != nil {
			return nil, at(v.start, err)
		}

		values = append(values, Value{Line: v.start, Text: text})
	}

	return values, nil
}
