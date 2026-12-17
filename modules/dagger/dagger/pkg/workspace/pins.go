// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"fmt"
	"strings"

	"dagger.io/dagger/core"
	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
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

// YAMLFiles are the patterns of the workspace's YAML files, the files a pin may
// be in.
var YAMLFiles = []string{"**/*.yaml", "**/*.yml"}

// PinFiles are what Pins reads: the YAML files, and the .krmignore that tells
// it which to leave alone.
var PinFiles = append([]string{krmignore.File}, YAMLFiles...)

// Pins returns every pin in the YAML files of dir, but those .krmignore tells the pin
// transformers to leave alone, such as examples that keep stale pins on purpose, read
// as the transformers read it. A line that names a setter in a form Pins cannot read
// is an error, since a pin read wrong is worse than one not read.
func Pins(ctx context.Context, dir *core.Directory) ([]Pin, error) {
	ignore, err := KRMIgnore(ctx, directory.Tree{Directory: dir})
	if err != nil {
		return nil, err
	}

	matches, err := Search(ctx, dir, setters.Default.Search(), YAMLFiles...)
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
			ps, ok := ParsePins(line)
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

// ParsePins reads one pin line, without its file: a Pin for each setter its
// template names, in the order it names them. The line is read as YAML, as
// setters.Write reads a file: a key, optionally a list item, whose scalar value
// carries the setter comment. It is false when the line is not a pin, or its
// value is not what its template writes.
func ParsePins(line string) ([]Pin, bool) {
	key, value, comment, ok := pinNode(line)
	if !ok {
		return nil, false
	}

	template, ok := setters.Default.Template(comment)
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
// item, and returns the key, the value as YAML reads it, and the value's line
// comment. It is false for any other line.
func pinNode(line string) (key, value, comment string, ok bool) {
	if !strings.Contains(line, setters.Default.Search()) {
		return "", "", "", false
	}

	var doc yaml.Node
	if yaml.Unmarshal([]byte(strings.TrimSpace(line)), &doc) != nil || len(doc.Content) != 1 {
		return "", "", "", false
	}

	n := doc.Content[0]
	if n.Kind == yaml.SequenceNode && len(n.Content) == 1 {
		n = n.Content[0]
	}

	if n.Kind != yaml.MappingNode || len(n.Content) != 2 || n.Content[1].Kind != yaml.ScalarNode {
		return "", "", "", false
	}

	return n.Content[0].Value, n.Content[1].Value, n.Content[1].LineComment, true
}

// KRMIgnore returns the .krmignore of source, which ignores nothing when
// source has none.
func KRMIgnore(ctx context.Context, source tree.Tree) (*krmignore.Matcher, error) {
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
