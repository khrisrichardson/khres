// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Governing returns the rules of rules that govern one of refs: for each
// image reference or release asset repository, those that Governors finds. A rule
// no ref leads to governs nothing: an earlier rule of its file takes each pin it
// would match, another file asks more of it, or no pin matches it at all.
func Governing(rules []Rule, refs []string) []Rule {
	var out []Rule

	for _, ref := range refs {
		for _, r := range Governors(rules, ref) {
			same := func(o Rule) bool { return o.File == r.File && o.Line == r.Line }
			if !slices.ContainsFunc(out, same) {
				out = append(out, r)
			}
		}
	}

	slices.SortFunc(out, func(a, b Rule) int { return a.Line - b.Line })

	return out
}

// Prune returns contents, a file holding an ImageVerificationConfig, keeping
// only the rules keep reports true for, each with the comment above it, and
// the rules that it drops. Every document is kept, and only those of that kind
// have rules. A rule is seen as Parse reads it, with its Line.
func Prune(contents string, keep func(Rule) bool) (pruned string, dropped []Rule, err error) {
	documents, err := documentsOf(contents)
	if err != nil {
		return "", nil, err
	}

	found := false

	for _, doc := range documents {
		if kind := field(doc.Content[0], "kind"); kind == nil || kind.Value != Kind {
			continue
		}

		found = true

		taken, pruneErr := pruneDocument(doc.Content[0], keep)
		if pruneErr != nil {
			return "", nil, pruneErr
		}

		dropped = append(dropped, taken...)
	}

	if !found {
		return "", nil, errors.New("no " + Kind + " document")
	}

	if len(dropped) == 0 {
		return contents, nil, nil
	}

	pruned, err = written(documents)
	if err != nil {
		return "", nil, err
	}

	return pruned, dropped, nil
}

// documentsOf returns each YAML document of contents.
func documentsOf(contents string) ([]*yaml.Node, error) {
	var documents []*yaml.Node

	dec := yaml.NewDecoder(strings.NewReader(contents))

	for {
		var doc yaml.Node

		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return documents, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read the policy: %w", err)
		}

		documents = append(documents, &doc)
	}
}

// pruneDocument leaves in config, an ImageVerificationConfig, only the rules keep reports
// true for, and returns the others.
func pruneDocument(config *yaml.Node, keep func(Rule) bool) (dropped []Rule, err error) {
	rules := field(config, "rules")
	if rules == nil || rules.Kind != yaml.SequenceNode {
		return nil, errors.New("no rules sequence")
	}

	kept := rules.Content[:0]
	for _, n := range rules.Content {
		var r Rule
		if err := n.Decode(&r); err != nil {
			return nil, fmt.Errorf("line %d: %w", n.Line, err)
		}

		r.Line = n.Line
		if keep(r) {
			kept = append(kept, n)

			continue
		}

		dropped = append(dropped, r)
	}

	rules.Content = kept

	return dropped, nil
}

// written returns documents as one YAML file.
func written(documents []*yaml.Node) (string, error) {
	var b bytes.Buffer

	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	enc.CompactSeqIndent()

	for _, doc := range documents {
		if err := enc.Encode(doc); err != nil {
			return "", fmt.Errorf("write the policy: %w", err)
		}
	}

	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("write the policy: %w", err)
	}

	return b.String(), nil
}

// field returns the value of key in m, or nil when m has none or is no mapping.
func field(m *yaml.Node, key string) *yaml.Node {
	if m.Kind != yaml.MappingNode {
		return nil
	}

	for pair := range slices.Chunk(m.Content, 2) {
		if pair[0].Value == key {
			return pair[1]
		}
	}

	return nil
}
