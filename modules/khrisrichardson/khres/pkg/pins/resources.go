// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/document"
)

// Resources returns each document of apiVersion and kind, or of any
// apiVersion when apiVersion is empty, among the YAML files of source the pin
// transformers read, such as the Transformers that configure them: found by
// what it is, wherever source keeps it, as document.Resources finds it.
// Patterns are what it reads.
func Resources(
	ctx context.Context, source tree.Tree, apiVersion, kind string,
) ([]document.Resource, error) {
	return document.Resources(ctx, source, apiVersion, kind)
}

// ExplicitTransformers returns the names of source's explicit Transformers, each the setter
// of the pins it configures, as Explicit reads them.
func ExplicitTransformers(ctx context.Context, source tree.Tree) ([]string, error) {
	explicit, err := Resources(ctx, source, "", "Transformer")
	if err != nil {
		return nil, err
	}

	names := make([]string, len(explicit))
	for i := range explicit {
		names[i] = explicit[i].Node.GetName()
	}

	return names, nil
}
