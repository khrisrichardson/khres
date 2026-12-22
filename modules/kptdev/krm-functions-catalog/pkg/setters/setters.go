// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package setters reads and writes setters: a YAML scalar's line comment,
// # <key>: <template>, whose template is the value with each part a setter
// writes as ${setter}, as kpt's apply-setters function reads them. A Marker is
// the key; Default is kpt's, kpt-set. One library reads and writes them, so
// every caller agrees on what a value's setters hold.
package setters

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
)

// ref is a setter in a template: ${setter}.
var ref = regexp.MustCompile(`\$\{([^}]+)\}`)

// Marker is the key of a setter's line comment, the <key> of # <key>: <template>.
// A consumer chooses it, and every reader and writer of the consumer's setters
// takes the one Marker, so none reads two keys.
type Marker string

// Default is the key a consumer has unless it names its own: kpt's, which the
// setters began as.
const Default Marker = "kpt-set"

// space is what the comment's parts may be spaced with, as \s matches in RE2.
const space = " \t\n\f\r"

// Search returns text every line that holds one of m's comments contains, to
// narrow a search by before Template reads each line it finds.
func (m Marker) Search() string {
	return string(m) + ":"
}

// Comment returns the line comment that holds template.
func (m Marker) Comment(template string) string {
	return "# " + m.Search() + " " + template
}

// Template returns the setter template a scalar's line comment holds, and false
// when the comment is not one of m's: #, the key and a colon, then the template,
// one run of characters that are not spaces.
func (m Marker) Template(lineComment string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(lineComment), "#")
	if !ok {
		return "", false
	}

	rest, ok = strings.CutPrefix(strings.TrimLeft(rest, space), m.Search())
	if !ok {
		return "", false
	}

	template := strings.Trim(rest, space)
	if template == "" || strings.ContainsAny(template, space) {
		return "", false
	}

	return template, true
}

// Names returns the setters template names, each once, in the order it first
// names them.
func Names(template string) []string {
	var names []string
	for _, m := range ref.FindAllStringSubmatch(template, -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}

	return names
}

// Values returns what each setter of template writes in value, read as kpt's
// apply-setters reads the values of the setters it is not given, so whatever
// writes one setter keeps the others: the value matched against the template,
// each setter a greedy wildcard. Unlike apply-setters, the whole value must
// match. It is false when template names no setter, the value does not match, a
// setter writes nothing, or a setter named twice writes two values.
func Values(template, value string) (map[string]string, bool) {
	refs := ref.FindAllStringSubmatchIndex(template, -1)
	if len(refs) == 0 {
		return nil, false
	}

	var pattern strings.Builder
	pattern.WriteString("^")

	last := 0
	for _, r := range refs {
		pattern.WriteString(regexp.QuoteMeta(template[last:r[0]]))
		pattern.WriteString("(.*)")

		last = r[1]
	}

	pattern.WriteString(regexp.QuoteMeta(template[last:]))
	pattern.WriteString("$")

	// A template is read from a file, so one that cannot compile, such as one
	// that is not UTF-8, reads no value rather than panicking.
	re, err := regexp.Compile(pattern.String())
	if err != nil {
		return nil, false
	}

	m := re.FindStringSubmatch(value)
	if m == nil {
		return nil, false
	}

	values := map[string]string{}

	for i, r := range refs {
		name, v := template[r[2]:r[3]], m[i+1]
		if prev, seen := values[name]; v == "" || seen && prev != v {
			return nil, false
		}

		values[name] = v
	}

	return values, true
}

// Render returns template with each setter replaced by its value in values, and
// false when values has none for a setter template names.
func Render(template string, values map[string]string) (string, bool) {
	ok := true
	out := ref.ReplaceAllStringFunc(template, func(r string) string {
		v, has := values[r[2:len(r)-1]]
		ok = ok && has

		return v
	})

	return out, ok
}

// Write returns contents, a YAML file, with every scalar whose template names a
// setter of values written from values, the template's other setters keeping
// what the scalar holds, in place and in the scalar's own style, and the lines
// it wrote. So whatever derives a fact writes it wherever a setter says the
// fact is used, and nowhere else.
//
// It fails on a scalar its template does not match, since that value was not
// written by its setters, on one that does not fit on its line, and on a key
// with no scalar beside it, whose line's comment YAML gives to the key.
func (m Marker) Write(
	contents string, values map[string]string,
) (written string, lines []int, err error) {
	dec := yaml.NewDecoder(bytes.NewBufferString(contents))

	var rs []inplace.Replacement

	for {
		var doc yaml.Node

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", nil, err
		}

		var walkErr error

		keys := map[*yaml.Node]bool{}

		Walk(&doc, func(node *yaml.Node) {
			if walkErr != nil {
				return
			}

			if node.Kind == yaml.MappingNode {
				for i := 0; i < len(node.Content); i += 2 {
					keys[node.Content[i]] = true
				}
			}

			r, ok, err := m.replacement(node, keys[node], values)
			if err != nil {
				walkErr = err
			} else if ok {
				rs = append(rs, r)
			}
		})

		if walkErr != nil {
			return "", nil, walkErr
		}
	}

	out, ok := inplace.Replace(contents, rs)
	if !ok {
		return "", nil, errors.New("a value is not where it was read")
	}

	lines = make([]int, 0, len(rs))
	for _, r := range rs {
		lines = append(lines, r.Line)
	}

	slices.Sort(lines)

	return out, lines, nil
}

// replacement returns how Write rewrites node, a scalar whose template names a
// setter of values, and false for any other node. It fails for a key.
func (m Marker) replacement(
	node *yaml.Node, key bool, values map[string]string,
) (r inplace.Replacement, ok bool, err error) {
	if node.Kind != yaml.ScalarNode {
		return inplace.Replacement{}, false, nil
	}

	template, ok := m.Template(node.LineComment)
	if !ok || !namesAny(template, values) {
		return inplace.Replacement{}, false, nil
	}

	if key {
		return inplace.Replacement{}, false, fmt.Errorf("line %d: %s has no value on its line "+
			"for %s to write", node.Line, node.Value, template)
	}

	current, ok := Values(template, node.Value)
	if !ok {
		return inplace.Replacement{}, false,
			fmt.Errorf("line %d: %q is not what %s writes", node.Line, node.Value, template)
	}

	maps.Copy(current, values)
	value, _ := Render(template, current)
	written := *node
	written.Value = value
	// The value takes the type its text reads as in the scalar's style,
	// unless the file tags it, as it would if it were typed in.
	if node.Style&yaml.TaggedStyle == 0 {
		written.Tag = ""
	}

	old, okOld := inplace.Scalar(node)

	repl, okNew := inplace.Scalar(&written)
	if !okOld || !okNew {
		return inplace.Replacement{}, false,
			fmt.Errorf("line %d: the value does not fit on its line", node.Line)
	}

	if !readsBack(repl, template, value, current) {
		return inplace.Replacement{}, false,
			fmt.Errorf("line %d: %q would not read back as written", node.Line, value)
	}

	return inplace.Replacement{Line: node.Line, Column: node.Column, Old: old, New: repl}, true, nil
}

// readsBack reports whether repl, a scalar as the encoder writes it, reads as
// value, and value as the values of template's setters in values: a value that is not
// UTF-8 is written as base64 binary, and one a setter leaves empty, or that
// template cannot tell apart, would not be read the same way again.
func readsBack(repl, template, value string, values map[string]string) bool {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(repl), &doc) != nil || len(doc.Content) != 1 ||
		doc.Content[0].Value != value {
		return false
	}

	back, ok := Values(template, value)
	if !ok {
		return false
	}

	for _, name := range Names(template) {
		if back[name] != values[name] {
			return false
		}
	}

	return true
}

// namesAny reports whether template names a setter of values.
func namesAny(template string, values map[string]string) bool {
	return slices.ContainsFunc(Names(template), func(name string) bool {
		_, ok := values[name]

		return ok
	})
}

// Walk calls fn on node and then on every node under it, depth first, in the
// order the document holds them.
func Walk(node *yaml.Node, fn func(*yaml.Node)) {
	fn(node)

	for _, child := range node.Content {
		Walk(child, fn)
	}
}
