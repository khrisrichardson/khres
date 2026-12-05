// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// update rewrites the golden files with the actual results.
var update = flag.Bool("update", false, "update golden files with actual results")

func TestBaseEngine_GoldenFiles(t *testing.T) {
	inputPath := "testdata/input.yaml"
	expectedPath := "testdata/expected.yaml"

	// 1. Load input
	input, err := os.ReadFile(inputPath)
	require.NoError(t, err)

	// 2. Initialize Engine & Index
	node := yaml.MustParse(string(input))
	idx := krm.NewIndex([]*yaml.RNode{node})

	engine := &BaseEngine[string]{
		Name:  testRepoURL,
		Index: idx,
		Status: &version.Status[string]{
			Resolved: &version.Version[string]{Value: "1.21.5"},
		},
	}

	// 3. Transform (Wrapping the single node in a slice)
	targetNode, ok := idx.ByGVKName["apps/v1/Deployment/nginx-deployment"]
	require.True(t, ok, "Resource not found in index")

	_, err = engine.ApplySetters([]*yaml.RNode{targetNode}, nil)
	require.NoError(t, err)

	actual := node.MustString()

	// 4. Update or Compare
	if *update {
		//nolint:gosec // G703: expectedPath is the test's own golden-file path.
		err := os.WriteFile(filepath.Clean(expectedPath), []byte(actual), 0o600)
		require.NoError(t, err)
		t.Logf("updated golden file: %s", expectedPath)
	} else {
		expected, err := os.ReadFile(expectedPath)
		require.NoError(t, err)
		require.Equal(t, string(expected), actual, "Output mismatch. Run with -update to refresh.")
	}
}
