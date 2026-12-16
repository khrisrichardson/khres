// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/kustomize/kyaml/resid"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// GVK is the group, version and kind of a resource; ToResid converts it to a resid.Gvk.
type GVK struct {
	// Group is the API group; empty for the core group.
	// +optional
	Group string `json:"group,omitempty" yaml:"group,omitempty"`

	// Version is the API version.
	// +optional
	Version string `json:"version,omitempty" yaml:"version,omitempty"`

	// Kind is the resource kind.
	// +optional
	Kind string `json:"kind,omitempty" yaml:"kind,omitempty"`
}

// APIVersion returns the "group/version" or "version" string.
func (g GVK) APIVersion() string {
	if g.Group != "" {
		return g.Group + "/" + g.Version
	}

	return g.Version
}

// ToResid converts g to a resid.Gvk.
func (g GVK) ToResid() resid.Gvk {
	return resid.Gvk{
		Group:   g.Group,
		Version: g.Version,
		Kind:    g.Kind,
	}
}

// TargetSelector selects resources of a ResourceList; a resource must satisfy every non-empty
// field.
type TargetSelector struct {
	// Path selects resources by their source file path (config.kubernetes.io/path).
	// +optional
	Path string `json:"path,omitempty" yaml:"path,omitempty"`

	// Gvk selects resources by Group, Version, and Kind.
	// +optional
	Gvk GVK `json:"gvk,omitzero" yaml:"gvk,omitempty"`

	// Name selects resources by metadata.name.
	// +optional
	Name string `json:"name,omitempty" yaml:"name,omitempty"`

	// Namespace selects resources by metadata.namespace.
	// +optional
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`

	// LabelSelector selects resources by labels (standard K8s requirement syntax).
	// +optional
	LabelSelector string `json:"labelSelector,omitempty" yaml:"labelSelector,omitempty"`

	// AnnotationSelector selects resources by annotations.
	// +optional
	AnnotationSelector string `json:"annotationSelector,omitempty" yaml:"annotationSelector,omitempty"`
}

// Matches returns true if the RNode satisfies all non-empty criteria in the selector.
func (ts *TargetSelector) Matches(node *yaml.RNode) bool {
	meta, _ := node.GetMeta()

	if ts.Path != "" && Path(node) != ts.Path {
		return false
	}

	if ts.Gvk.Kind != "" {
		selectorGvk := ts.Gvk.ToResid()

		nodeGvk := resid.GvkFromNode(node)
		if !nodeGvk.IsSelected(&selectorGvk) {
			return false
		}
	}

	if ts.Name != "" && meta.Name != ts.Name {
		return false
	}

	if ts.Namespace != "" && meta.Namespace != ts.Namespace {
		return false
	}

	if ts.LabelSelector != "" {
		s, err := labels.Parse(ts.LabelSelector)
		if err != nil || !s.Matches(labels.Set(meta.Labels)) {
			return false
		}
	}

	if ts.AnnotationSelector != "" {
		s, err := labels.Parse(ts.AnnotationSelector)
		if err != nil || !s.Matches(labels.Set(node.GetAnnotations())) {
			return false
		}
	}

	return true
}
