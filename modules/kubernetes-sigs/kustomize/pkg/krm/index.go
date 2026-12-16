// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"fmt"

	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/kio/kioutil"
	"sigs.k8s.io/kustomize/kyaml/resid"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// verbosityDebug is the klog verbosity used for debug-level messages.
const verbosityDebug = 4

// Index holds lookup tables over the resources of a KRM ResourceList.
type Index struct {
	// ByGVKName maps "apiVersion/kind/name" to a specific RNode.
	ByGVKName map[string]*yaml.RNode

	// ByPath maps the file path annotation to all resources in that file.
	ByPath map[string][]*yaml.RNode

	// ByName maps a name to all resources sharing that name across GVKs.
	ByName map[string][]*yaml.RNode

	// ByNamespace maps a metadata.namespace to all resources contained within it.
	ByNamespace map[string][]*yaml.RNode
}

// NewIndex builds an Index in one pass over items, skipping resources whose metadata cannot be
// read.
func NewIndex(items []*yaml.RNode) *Index {
	idx := &Index{
		ByGVKName:   make(map[string]*yaml.RNode),
		ByPath:      make(map[string][]*yaml.RNode),
		ByName:      make(map[string][]*yaml.RNode),
		ByNamespace: make(map[string][]*yaml.RNode),
	}

	for _, item := range items {
		meta, err := item.GetMeta()
		if err != nil {
			klog.V(verbosityDebug).InfoS("skipping indexing for malformed resource", "error", err)

			continue
		}

		// GvkFromNode handles core-group apiVersions that have no slash.
		nodeGvk := resid.GvkFromNode(item)

		gvkNameKey := fmt.Sprintf("%s/%s/%s", nodeGvk.ApiVersion(), nodeGvk.Kind, meta.Name)
		idx.ByGVKName[gvkNameKey] = item
		idx.ByName[meta.Name] = append(idx.ByName[meta.Name], item)

		if meta.Namespace != "" {
			idx.ByNamespace[meta.Namespace] = append(idx.ByNamespace[meta.Namespace], item)
		}

		if path := Path(item); path != "" {
			idx.ByPath[path] = append(idx.ByPath[path], item)
		}
	}

	return idx
}

// SelectTargets returns the nodes matching any selector, without duplicates.
// It narrows by path or by name through the index before scanning allItems.
func (idx *Index) SelectTargets(
	selectors []TargetSelector, allItems []*yaml.RNode,
) []*yaml.RNode {
	var matched []*yaml.RNode

	seen := make(map[*yaml.RNode]bool)

	for i := range selectors {
		ts := &selectors[i]
		for _, node := range idx.candidates(ts, allItems) {
			if !seen[node] && ts.Matches(node) {
				matched = append(matched, node)
				seen[node] = true
			}
		}
	}

	return matched
}

// candidates returns the nodes worth testing against a selector, using the
// narrowest available lookup table.
func (idx *Index) candidates(ts *TargetSelector, allItems []*yaml.RNode) []*yaml.RNode {
	if ts.Path != "" && ts.Gvk.Kind == "" && ts.Name == "" {
		return idx.ByPath[ts.Path]
	}

	// By name rather than by apiVersion/kind/name: a selector may give a partial GVK, and
	// resources sharing a GVK and name in different namespaces are all candidates.
	if ts.Name != "" {
		return idx.ByName[ts.Name]
	}

	// Selectors on labels, annotations or namespace need every item.
	return allItems
}

// Get returns the resource with the given apiVersion, kind and name.
func (idx *Index) Get(apiVersion, kind, name string) (*yaml.RNode, bool) {
	key := fmt.Sprintf("%s/%s/%s", apiVersion, kind, name)
	node, ok := idx.ByGVKName[key]

	return node, ok
}

// FindByName returns all resources with the given name, whatever their GVK.
func (idx *Index) FindByName(name string) []*yaml.RNode {
	return idx.ByName[name]
}

// FindByPath returns all resources in the file at path.
func (idx *Index) FindByPath(path string) []*yaml.RNode {
	return idx.ByPath[path]
}

// Path returns the file node was read from, as kyaml records it: by its
// internal path annotation, or the legacy config.kubernetes.io/path that older
// orchestrators write.
func Path(node *yaml.RNode) string {
	path, _, _ := kioutil.GetFileAnnotations(node)

	return path
}
