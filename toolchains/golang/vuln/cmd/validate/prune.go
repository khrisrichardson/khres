// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"

	"dagger/vuln-validate/internal/dagger"
)

// Pruned returns accepted.yaml, as source holds it, without what no longer
// holds: a binary's entry once no pinned binary reaches its vulnerability, or
// a tagged release fixes it, and a crate's or npm tool's ID once its locked
// dependencies no longer have it, with the entry once none is left. It reads
// the same scans Binaries, Crates and Npm do, so they agree. It only drops: an entry is
// added by a person, with its reason. A file it drops nothing from comes back
// as it was.
func (*VulnValidate) Pruned(ctx context.Context, source *dagger.Directory) (string, error) {
	contents, err := source.File(acceptedFile).Contents(ctx)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", acceptedFile, err)
	}

	binaries, err := binaryFindings(ctx, source)
	if err != nil {
		return "", err
	}

	crates, err := pinnedCrateFindings(ctx, source)
	if err != nil {
		return "", err
	}

	npm, err := npmFindings(ctx, source)
	if err != nil {
		return "", err
	}

	pruned, err := prune(contents, binaries, slices.Concat(crates, npm))
	if err != nil {
		return "", fmt.Errorf("%s: %w", acceptedFile, err)
	}

	return pruned, nil
}

// prune returns contents, an accepted list, keeping a binary's entry only
// while a finding of binaries matches it and no tagged release fixes that
// finding, and a crate's or npm tool's IDs only while locked has each.
func prune(contents string, binaries []finding, locked []lockFinding) (string, error) {
	doc, list, err := acceptedSequence(contents)
	if err != nil {
		return "", err
	}

	open := map[string]bool{}
	for _, f := range binaries {
		open[f.binary+" "+f.id] = !f.fixed
	}

	held := map[string]bool{}
	for _, f := range locked {
		held[string(f.kind)+" "+f.owner+" "+f.id] = true
	}

	changed := false

	kept := list.Content[:0]
	for _, n := range list.Content {
		keep, dropped, entryErr := pruneEntry(n, open, held)
		if entryErr != nil {
			return "", entryErr
		}

		changed = changed || dropped

		if keep {
			kept = append(kept, n)
		}
	}

	if !changed {
		return contents, nil
	}

	if list.Content = kept; len(kept) == 0 {
		list.Style = yaml.FlowStyle
	}

	return encode(doc)
}

// pruneEntry drops what no longer holds of n, an entry of the accepted list:
// a crate's or npm tool's IDs held lacks, as kind, owner and ID. It reports
// whether to keep the entry, which a binary's open lacks, as binary and ID, or
// a crate's or npm tool's with no ID left, does not; and whether it dropped
// anything.
func pruneEntry(n *yaml.Node, open, held map[string]bool) (keep, dropped bool, err error) {
	var a accepted
	if err = n.Decode(&a); err != nil {
		return false, false, fmt.Errorf("line %d: %w", n.Line, err)
	}

	if a.Binary != "" {
		keep = open[a.Binary+" "+a.ID]

		return keep, !keep, nil
	}

	ids := mappingValue(n, "ids")

	kind, owner := a.lockOwner()
	if kind == "" || ids == nil {
		return true, false, nil
	}

	still := ids.Content[:0]
	for _, id := range ids.Content {
		if held[string(kind)+" "+owner+" "+id.Value] {
			still = append(still, id)
		}
	}

	dropped = len(still) < len(ids.Content)
	ids.Content = still

	return len(still) > 0, dropped, nil
}

// acceptedSequence parses contents, an accepted list, and returns its document
// and the sequence of its entries.
func acceptedSequence(contents string) (doc, list *yaml.Node, err error) {
	doc = &yaml.Node{}
	if parseErr := yaml.Unmarshal([]byte(contents), doc); parseErr != nil {
		return nil, nil, parseErr
	}

	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 ||
		doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errors.New("not one YAML mapping")
	}

	list = mappingValue(doc.Content[0], "accepted")
	if list == nil || list.Kind != yaml.SequenceNode {
		return nil, nil, errors.New("no accepted sequence")
	}

	return doc, list, nil
}

// encode returns doc as YAML in the workspace's style: two spaces deep, with a
// sequence at its parent key's indentation, as the list is written.
func encode(doc *yaml.Node) (string, error) {
	var b bytes.Buffer

	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	enc.CompactSeqIndent()

	if err := enc.Encode(doc); err != nil {
		return "", err
	}

	if err := enc.Close(); err != nil {
		return "", err
	}

	return b.String(), nil
}

// mappingValue returns the value of key in the mapping m, or nil.
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	return nil
}
