// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"fmt"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/kube-openapi/pkg/validation/spec"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
)

// Resource is *T, a resource type with Kubernetes type and object metadata that
// fills in its own defaults, as a function's configuration resource does.
type Resource[T any] interface {
	*T
	GetName() string
	SetName(name string)
	SetGroupVersionKind(gvk schema.GroupVersionKind)
	// Default fills in every unset field, as framework.Defaulter does.
	Default() error
}

// NewResource returns a resource of type T and kind gvk named name, with its defaults
// filled in: one no file declares, such as for a source a setter names.
func NewResource[T any, PT Resource[T]](gvk GVK, name string) PT {
	r := PT(new(T))
	r.SetGroupVersionKind(schema.GroupVersionKind{
		Group: gvk.Group, Version: gvk.Version, Kind: gvk.Kind,
	})
	r.SetName(name)
	// Defaults fill in fields; an error is Validate's to report.
	_ = r.Default()

	return r
}

// Schema returns the OpenAPI schema of the resource of kind gvk that crd, its
// CustomResourceDefinition, defines: what a resource's Schema method returns, as
// framework.ValidationSchemaProvider asks.
func Schema(gvk GVK, crd string) (*spec.Schema, error) {
	s, err := framework.SchemaFromFunctionDefinition(gvk.ToResid(), crd)
	if err != nil {
		return nil, fmt.Errorf("parsing %s schema: %w", gvk.Kind, err)
	}

	return s, nil
}

// DefaultTargets returns targets or, when it has none, one selector that selects
// every resource.
func DefaultTargets(targets []TargetSelector) []TargetSelector {
	if len(targets) == 0 {
		return []TargetSelector{{}}
	}

	return targets
}
