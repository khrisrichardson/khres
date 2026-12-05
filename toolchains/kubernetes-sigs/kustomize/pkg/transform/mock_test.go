// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
)

// Shared fixture values for the transform tests.
const (
	testHost    = "github.com"
	testRepoURL = "https://github.com"
)

// mockProcessor implements krm.TransformerProcessor for integration testing.
type mockProcessor struct {
	resolvedValue  string
	supportedHosts []string
}

// Process mimics the BatchProcessor logic: Discovery -> Indexing -> Mutation.
func (m *mockProcessor) Process(_ context.Context, rl *framework.ResourceList) error {
	discovery := NewDiscovery(m.supportedHosts, nil)
	idx := krm.NewIndex(rl.Items)

	// Keep track of engines created to avoid duplicate processing
	engines := make(map[string]*BaseEngine[string])

	for _, item := range rl.Items {
		urls := discovery.ScanAST(item.YNode())
		for _, u := range urls {
			if _, exists := engines[u]; exists {
				continue
			}

			engine := &BaseEngine[string]{
				Name:  u,
				Index: idx,
				// Targets: ensure we match the current file path
				Selectors: []krm.TargetSelector{{
					Path: item.GetAnnotations()[annotationPath],
				}},
				Paths: []string{"data.version"},
				Status: &version.Status[string]{
					Resolved: &version.Version[string]{
						Value: m.resolvedValue,
						Data:  m.resolvedValue,
					},
				},
			}
			engines[u] = engine
		}
	}

	// Apply mutations once per discovered engine
	for _, engine := range engines {
		if err := engine.ApplyPathOverrides(rl.Items); err != nil {
			return err
		}
	}

	return nil
}
