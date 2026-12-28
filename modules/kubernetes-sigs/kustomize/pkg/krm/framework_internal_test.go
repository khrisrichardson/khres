// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// stubProcessor records whether it was called and returns a fixed result.
type stubProcessor struct {
	called bool
}

func (s *stubProcessor) Process(_ context.Context, rl *framework.ResourceList) error {
	s.called = true
	// Simulate an engine reporting a change
	rl.Results = append(rl.Results, &framework.Result{
		Message:  "updated to v2.0.0",
		Severity: framework.Info,
		File:     &framework.File{Path: fileCM},
	})

	return nil
}

func TestExecuteStandardPipeline_AuditReporting(t *testing.T) {
	tmpDir := t.TempDir()
	pkgDir := filepath.Join(tmpDir, "pkg")
	resultsDir := filepath.Join(tmpDir, "results")

	require.NoError(t, os.MkdirAll(pkgDir, 0o750))

	// Create a dummy input file
	manifest := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: test\n"
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, fileCM), []byte(manifest), 0o600))

	cfg := StandardRunnerConfig{
		PackagePath: pkgDir,
		ResultsDir:  resultsDir,
	}
	proc := &stubProcessor{}

	// Execute the pipeline
	err := ExecuteStandardPipeline(context.Background(), cfg, proc)
	require.NoError(t, err)
	assert.True(t, proc.called)

	// Verify results.yaml was created
	resultsFile := filepath.Join(resultsDir, "results.yaml")
	require.FileExists(t, resultsFile)

	// Verify content of results.yaml
	data, err := os.ReadFile(filepath.Clean(resultsFile))
	require.NoError(t, err)

	var results framework.Results
	require.NoError(t, yaml.Unmarshal(data, &results))
	require.Len(t, results, 1)
	assert.Equal(t, "updated to v2.0.0", results[0].Message)
	assert.Equal(t, fileCM, results[0].File.Path)
}
