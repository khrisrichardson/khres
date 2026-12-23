// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins reads a workspace's pins: the values of YAML files that a
// `# kpt-set` setter writes, as kpt's setters package reads one, in the files
// kpt's .krmignore does not leave out, and finds the KRM functions, among
// which are those that resolve them. It owns what the engine knows of them,
// and registers it from its init: the parts of a file a generator may own of
// its pins, with declaration.RegisterPart, and the stand-ins Files, for the
// files that hold pins, and Transformers and FunctionSources, for what the KRM
// functions are built from, with discovery.Register.
//
// It rests on the engine's declaration, discovery and tree packages, on the
// marker and sources packages, on Go's module package, for the files a KRM
// function's Go packages embed, on kpt's setters and krmignore packages, and
// on kustomize's krm/function package, which finds the KRM functions, and
// krm/document, which finds the KRM documents. It reads a tree.Tree, with no
// Dagger in it.
package pins

import (
	"context"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// Pin is one setter of a pinned value in a YAML file: a key whose value a
// `# kpt-set` template writes. A template with several setters, such as an
// image whose path and tag come from two sources, gives one Pin per setter.
type Pin struct {
	// File is the file's path from the workspace root.
	File string
	// Key is the key whose value the template writes.
	Key string
	// Value is the value, as YAML reads it.
	Value string
	// Template is the setter comment, the value with each setter as ${setter}.
	Template string
	// Setter is the setter, between ${ and }.
	Setter string
	// pinned is the part of Value the setter writes.
	pinned string
}

// Pinned returns the part of Value the setter writes.
func (p *Pin) Pinned() string {
	return p.pinned
}

// Tag returns the release the setter pins: what it writes, without the digest
// or commit after @, as v1.14.7 for v1.14.7@sha256:....
func (p *Pin) Tag() string {
	tag, _, _ := strings.Cut(p.pinned, "@")

	return tag
}

// Patterns are what Read reads: the YAML files, and the .krmignore that tells
// it which to leave alone.
var Patterns = append([]string{krmignore.File}, declaration.YAMLFiles...)

// Read returns every pin in the YAML files of source, but those .krmignore
// tells the pin transformers to leave alone, such as examples that keep stale
// pins on purpose, read as the transformers read it. A line that names a
// setter in a form Read cannot read is an error, since a pin read wrong is
// worse than one not read.
func Read(ctx context.Context, source tree.Tree) ([]Pin, error) {
	ignore, err := krmIgnore(ctx, source)
	if err != nil {
		return nil, err
	}

	matches, err := source.Search(ctx, setters.Default.Search(), declaration.YAMLFiles)
	if err != nil {
		return nil, err
	}

	var pins []Pin

	for _, m := range matches {
		file, lines := m.File, m.Lines
		if ignore.Ignored(file) {
			continue
		}

		for line := range strings.Lines(lines) {
			ps, ok := Parse(line)
			if !ok {
				return nil, fmt.Errorf("%s: a pin that cannot be read: %s", file, strings.TrimSpace(line))
			}

			for i := range ps {
				ps[i].File = file
			}

			pins = append(pins, ps...)
		}
	}

	return pins, nil
}

// Parse reads one pin line, without its file: a Pin for each setter its
// template names, in the order it names them. The line is read as YAML, as
// setters.Write reads a file: a key, optionally a list item, whose scalar value
// carries the setter comment. It is false when the line is not a pin, or its
// value is not what its template writes.
func Parse(line string) ([]Pin, bool) {
	key, scalar, ok := pinNode(line)
	if !ok {
		return nil, false
	}

	value := scalar.Value

	template, ok := setters.Default.Template(scalar.LineComment)
	if !ok {
		return nil, false
	}

	values, ok := setters.Values(template, value)
	if !ok {
		return nil, false
	}

	names := setters.Names(template)

	pins := make([]Pin, 0, len(names))
	for _, name := range names {
		pins = append(pins, Pin{
			Key: key, Value: value, Template: template, Setter: name, pinned: values[name],
		})
	}

	return pins, true
}

// pinNode reads line as one YAML key and its scalar value, optionally a list
// item, and returns the key and the value as YAML reads them, the value with its
// line comment and its column in the line without the space around it. It is
// false for any other line.
func pinNode(line string) (key string, value *yaml.Node, ok bool) {
	if !strings.Contains(line, setters.Default.Search()) {
		return "", nil, false
	}

	var doc yaml.Node
	if yaml.Unmarshal([]byte(strings.TrimSpace(line)), &doc) != nil || len(doc.Content) != 1 {
		return "", nil, false
	}

	n := doc.Content[0]
	if n.Kind == yaml.SequenceNode && len(n.Content) == 1 {
		n = n.Content[0]
	}

	if n.Kind != yaml.MappingNode || len(n.Content) != 2 || n.Content[1].Kind != yaml.ScalarNode {
		return "", nil, false
	}

	return n.Content[0].Value, n.Content[1], true
}

// krmIgnore returns the .krmignore of source, which ignores nothing when
// source has none.
func krmIgnore(ctx context.Context, source tree.Tree) (*krmignore.Matcher, error) {
	exists, err := source.Exists(ctx, krmignore.File)
	if err != nil || !exists {
		return krmignore.New(""), err
	}

	contents, err := source.Contents(ctx, krmignore.File)
	if err != nil {
		return nil, err
	}

	return krmignore.New(contents), nil
}
