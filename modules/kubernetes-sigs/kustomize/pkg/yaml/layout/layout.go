// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package layout formats YAML as kyaml writes it, and changes its layout alone.
//
// Format's style is the one kubectl and kustomize write: two spaces deep, with
// a sequence at its parent key's indentation. It keeps every comment and every
// key's order, and refuses a rewrite that would change the data or lose a
// comment.
//
// It rests on kyaml and go.yaml.in/yaml, with no Dagger in it.
package layout

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"sigs.k8s.io/kustomize/kyaml/kio"
)

// Format returns in, YAML of one or more documents, as kyaml writes it. It
// writes a scalar on one line unless its value holds a line break, so a long
// value that should read across lines is a literal block, written with |. YAML
// with no document, such as a file of comments alone, stays as it is.
//
// It fails when what kyaml writes does not hold the same documents and the
// same comments, such as when it leaves an empty document out, or would change
// again when formatted again.
func Format(in string) (string, error) {
	return onlyLayout(in, write)
}

// onlyLayout returns in as write writes it, or an error when that changes more
// than its layout.
func onlyLayout(in string, write func(string) (string, error)) (string, error) {
	before, err := documents(in)
	if err != nil {
		return "", err
	}

	if len(before) == 0 {
		return in, nil
	}

	out, err := write(in)
	if err != nil {
		return "", err
	}

	after, err := documents(out)
	if err != nil {
		return "", fmt.Errorf("formatting writes YAML that does not parse: %w", err)
	}

	if err := same(before, after); err != nil {
		return "", fmt.Errorf("formatting would change more than the layout: %w", err)
	}

	if again, err := write(out); err != nil || again != out {
		return "", errors.Join(errUnsettled, err)
	}

	return out, nil
}

// errUnsettled is YAML that is never laid out: a stale check of it would fail
// whatever was committed.
var errUnsettled = errors.New("formatting what it writes would change it again")

// write returns in as kyaml writes it. kyaml reads and writes streams of
// Kubernetes resources, which it changes as it goes unless told not to: it
// takes a List apart into its items, fails on a sequence that no key holds, and
// takes the annotations it orders resources by out of each.
func write(in string) (string, error) {
	var out bytes.Buffer

	err := kio.Pipeline{
		Inputs: []kio.Reader{&kio.ByteReader{
			Reader: strings.NewReader(in), OmitReaderAnnotations: true,
			DisableUnwrapping: true, WrapBareSeqNode: true,
		}},
		Outputs: []kio.Writer{&kio.ByteWriter{Writer: &out, KeepReaderAnnotations: true}},
	}.Execute()

	return out.String(), err
}

// documents returns the documents of in.
func documents(in string) ([]*yaml.Node, error) {
	var out []*yaml.Node

	for decoder := yaml.NewDecoder(strings.NewReader(in)); ; {
		var doc yaml.Node

		err := decoder.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read the YAML: %w", err)
		}

		out = append(out, &doc)
	}
}

// same fails naming the first difference between the documents before and
// after, other than their layout.
func same(before, after []*yaml.Node) error {
	if len(before) != len(after) {
		return fmt.Errorf("it holds %d documents, and would hold %d", len(before), len(after))
	}

	for i := range before {
		if at := differs(before[i], after[i]); at != nil {
			return fmt.Errorf("the value on line %d would not be the same", at.Line)
		}
	}

	left := comments(after)

	for _, c := range comments(before) {
		i := slices.Index(left, c)
		if i < 0 {
			return fmt.Errorf("the comment %q would be lost", c)
		}

		left = slices.Delete(left, i, i+1)
	}

	return nil
}

// differs returns the first node of a that b holds otherwise, or nil when b
// holds the same data. Its nodes are compared, not the values they decode to,
// since those lose anchors, and tell no NaN from another.
func differs(a, b *yaml.Node) *yaml.Node {
	if a.Kind != b.Kind || a.ShortTag() != b.ShortTag() || a.Value != b.Value ||
		a.Anchor != b.Anchor || len(a.Content) != len(b.Content) {
		return a
	}

	for i := range a.Content {
		if at := differs(a.Content[i], b.Content[i]); at != nil {
			return at
		}
	}

	return nil
}

// comments returns each line of the comments of nodes, and of what they hold.
func comments(nodes []*yaml.Node) []string {
	var out []string

	for _, n := range nodes {
		for _, c := range []string{n.HeadComment, n.LineComment, n.FootComment} {
			for line := range strings.Lines(c) {
				if line = strings.TrimSpace(line); line != "" {
					out = append(out, line)
				}
			}
		}

		out = append(out, comments(n.Content)...)
	}

	return out
}
