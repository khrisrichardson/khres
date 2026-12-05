// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/toolchains/git/git/internal/providertest"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

func TestAuthFailure_GracefulSkip(t *testing.T) {
	mockLister := new(providertest.MockLister)
	// Use a completely random URL
	uniqueURL := fmt.Sprintf("https://github.com/%d", time.Now().UnixNano())

	gt := v1alpha1.NewVirtualTransformer(uniqueURL)
	engine := transform.NewGitEngine(gt, krm.NewIndex(nil))
	engine.Lister = mockLister

	mockLister.On("List", mock.Anything, mock.Anything).
		Return(nil, errors.New("authentication required")).Once()

	err := engine.CollectData(context.Background())
	require.Error(t, err) // This will now catch the error from the remote lister
}

func TestGitEngine_CollectAndProcess(t *testing.T) {
	mockLister := new(providertest.MockLister)
	repoURL := "https://github.com"

	// Create real plumbing references using the helper
	fakeRefs := []*plumbing.Reference{
		providertest.NewRef("refs/tags/v1.1.0", "0000000000000000000000000000000000000000"),
		providertest.NewRef("refs/tags/v1.2.3", "a1b2c3d4e5f60000000000000000000000000000"),
	}

	// IMPORTANT: The URL in the comment must match the Engine name (repoURL) exactly
	// so the applysetters filter can link the manifest field to this engine.
	inputYAML := fmt.Sprintf(`
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-app
  annotations:
    config.kubernetes.io/path: deploy.yaml
spec:
  template:
    spec:
      containers:
      - name: web
        image: my-repo/my-app:v1.1.0 # kpt-set: ${%s}
`, repoURL)

	auditYAML := fmt.Sprintf(`
apiVersion: v1
kind: ConfigMap
metadata:
  name: version-report
data:
  sha: old # kpt-set: ${%s?ref/hash/short}
`, repoURL)

	nodes := []*yaml.RNode{
		yaml.MustParse(inputYAML),
		yaml.MustParse(auditYAML),
	}
	idx := krm.NewIndex(nodes)

	gt := v1alpha1.NewVirtualTransformer(repoURL)
	engine := transform.NewGitEngine(gt, idx)
	engine.Lister = mockLister

	// Set expectation: return our fake tags
	mockLister.On("List", mock.Anything, mock.AnythingOfType("*v1alpha1.GitRepository")).
		Return(fakeRefs, nil).Once()

	ctx := context.Background()

	// Fetch data (populates engine.Base.Status.Candidates)
	err := engine.CollectData(ctx)
	require.NoError(t, err)

	// Process mutation (Selects v1.2.3 and updates YAML)
	err = engine.Base.Process(nodes, engine.FilterRe)
	require.NoError(t, err)

	out := nodes[0].MustString()
	// We expect "v1.2.3" because our semver policy preserves the original 'v' prefix
	assert.Contains(t, out, "v1.2.3", "Standard image tag should be updated to v1.2.3")

	auditOut := nodes[1].MustString()
	assert.Contains(t, auditOut, "a1b2c3d", "Short hash setter should be updated to a1b2c3d")

	// Verify audit results were generated in the base engine
	results := engine.Base.Results()
	require.NotEmpty(t, results, "Should have generated at least one audit result")
	assert.Equal(t, fmt.Sprintf("[%s] updated to v1.2.3", repoURL), results[0].Message)
}
