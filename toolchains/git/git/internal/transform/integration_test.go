// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"flag"
	"fmt"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/git/git/internal/providertest"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

var klogOnce sync.Once

func setupKlog() {
	klogOnce.Do(func() {
		klog.InitFlags(nil)

		_ = flag.Set("v", "4")
		_ = flag.Set("logtostderr", "true")
	})
}

func TestGitEngine_Integration(t *testing.T) {
	setupKlog()

	mockLister := new(providertest.MockLister)
	// Use a unique, full URL for this test
	repoURL := "https://github.com/org/repo"

	fakeRefs := []*plumbing.Reference{
		providertest.NewRef("refs/tags/v1.2.3", "a1b2c3d4e5f60000000000000000000000000000"),
	}

	inputYAML := fmt.Sprintf(`
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
data:
  version: v0.0.0 # kpt-set: ${%s}
`, repoURL)

	nodes := []*yaml.RNode{yaml.MustParse(inputYAML)}
	rl := &framework.ResourceList{Items: nodes}
	idx := krm.NewIndex(rl.Items)

	// Initialize engine with the same repoURL
	gt := v1alpha1.NewVirtualTransformer(repoURL)
	engine := transform.NewGitEngine(gt, idx)
	engine.Lister = mockLister

	mockLister.On("List", mock.Anything, mock.AnythingOfType("*v1alpha1.GitRepository")).
		Return(fakeRefs, nil).Once()

	require.NoError(t, engine.CollectData(context.Background()))
	require.NoError(t, engine.Base.Process(rl.Items, engine.FilterRe))

	out := nodes[0].MustString() // Stringify the specific node
	assert.Contains(t, out, "version: v1.2.3")
}
