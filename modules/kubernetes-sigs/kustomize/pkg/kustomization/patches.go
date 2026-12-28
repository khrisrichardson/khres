// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"bytes"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// The fields of a kustomization whose entries patch the resources a target
// selects: patches, when an entry names a target, and the deprecated
// patchesJson6902, whose entries always do.
const (
	PatchesField         = "patches"
	PatchesJSON6902Field = "patchesJson6902"
)

// targetKey is the key of a patch entry's target.
const targetKey = "target"

// A Patch is an entry of a kustomization that patches the resources its
// target selects: kustomize builds without an error when the target selects
// none, so such a patch can change nothing and say nothing.
type Patch struct {
	// Field is the kustomization's field the entry is in, PatchesField or
	// PatchesJSON6902Field.
	Field string
	// Index is the entry's position in that field.
	Index int
	// Line is the entry's line in the kustomization file, counted from 1.
	Line int
}

// TargetedPatches returns the patches of the kustomization in contents that
// name a target, in file order: every entry of patches with a target, and every
// entry of patchesJson6902. An entry of patches without one is a
// strategic-merge patch kustomize matches by its own name, and fails on when
// nothing matches.
func TargetedPatches(contents string) ([]Patch, error) {
	root, err := mapping(contents)
	if err != nil || root == nil {
		return nil, err
	}

	var found []Patch

	for _, field := range []string{PatchesField, PatchesJSON6902Field} {
		entries := value(root, field)
		if entries == nil || entries.Kind != yaml.SequenceNode {
			continue
		}

		for i, entry := range entries.Content {
			if field == PatchesField && value(entry, targetKey) == nil {
				continue
			}

			found = append(found, Patch{Field: field, Index: i, Line: entry.Line})
		}
	}

	return found, nil
}

// WithoutPatch returns the kustomization in contents without patch's entry,
// all else as it was, so a build of it shows what the patch changes.
func WithoutPatch(contents string, patch Patch) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &doc); err != nil {
		return "", fmt.Errorf("read the kustomization: %w", err)
	}

	root := documentRoot(&doc)

	entries := value(root, patch.Field)
	if entries == nil || entries.Kind != yaml.SequenceNode ||
		patch.Index < 0 || patch.Index >= len(entries.Content) {
		return "", fmt.Errorf("the kustomization has no entry %d in %s", patch.Index, patch.Field)
	}

	entries.Content = slices.Delete(entries.Content, patch.Index, patch.Index+1)

	var out bytes.Buffer

	encoder := yaml.NewEncoder(&out)
	if err := encoder.Encode(&doc); err != nil {
		return "", fmt.Errorf("write the kustomization: %w", err)
	}

	if err := encoder.Close(); err != nil {
		return "", fmt.Errorf("write the kustomization: %w", err)
	}

	return out.String(), nil
}

// mapping returns the top-level mapping of the YAML document in contents, or
// nil when it holds none.
func mapping(contents string) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &doc); err != nil {
		return nil, fmt.Errorf("read the kustomization: %w", err)
	}

	return documentRoot(&doc), nil
}

// documentRoot returns doc's top-level mapping, or nil when it has none.
func documentRoot(doc *yaml.Node) *yaml.Node {
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 ||
		doc.Content[0].Kind != yaml.MappingNode {
		return nil
	}

	return doc.Content[0]
}

// value returns the value of key in node, a mapping, or nil when node is no
// mapping or has no such key.
func value(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}

	// A mapping's content alternates key and value.
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}

	return nil
}
