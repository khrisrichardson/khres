// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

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
// the rules that it drops. A rule is seen as Parse reads it, with its Line.
func Prune(contents string, keep func(Rule) bool) (pruned string, dropped []Rule, err error) {
	var doc yaml.Node
	if parseErr := yaml.Unmarshal([]byte(contents), &doc); parseErr != nil {
		return "", nil, fmt.Errorf("read the policy: %w", parseErr)
	}

	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 ||
		doc.Content[0].Kind != yaml.MappingNode {
		return "", nil, errors.New("not one YAML mapping")
	}

	rules := field(doc.Content[0], "rules")
	if rules == nil || rules.Kind != yaml.SequenceNode {
		return "", nil, errors.New("no rules sequence")
	}

	kept := rules.Content[:0]
	for _, n := range rules.Content {
		var r Rule
		if err = n.Decode(&r); err != nil {
			return "", nil, fmt.Errorf("line %d: %w", n.Line, err)
		}

		r.Line = n.Line
		if keep(r) {
			kept = append(kept, n)

			continue
		}

		dropped = append(dropped, r)
	}

	if len(dropped) == 0 {
		return contents, nil, nil
	}

	rules.Content = kept

	var b bytes.Buffer

	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	enc.CompactSeqIndent()

	if encErr := enc.Encode(&doc); encErr != nil {
		return "", nil, fmt.Errorf("write the policy: %w", encErr)
	}

	if closeErr := enc.Close(); closeErr != nil {
		return "", nil, fmt.Errorf("write the policy: %w", closeErr)
	}

	return b.String(), dropped, nil
}

// field returns the value of key in the mapping m, or nil.
func field(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	return nil
}
