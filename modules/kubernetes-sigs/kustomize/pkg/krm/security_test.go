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
)

// TestLocalPackageReader_SymlinkTraversal verifies that the framework
// rejects symbolic links that point outside the package directory
// to prevent sensitive data leakage (e.g., /etc/passwd).
func TestLocalPackageReader_SymlinkTraversal(t *testing.T) {
	// 1. Setup: Create a temporary root directory
	tmpRoot := t.TempDir()

	// Create a "secret" file OUTSIDE the package that should never be read
	secretPath := filepath.Join(tmpRoot, "secret.txt")
	secretContent := "sensitive-data-do-not-leak"
	require.NoError(t, os.WriteFile(secretPath, []byte(secretContent), 0o600))

	// Create the "package" directory that our transformer will target
	pkgDir := filepath.Join(tmpRoot, "my-package")
	require.NoError(t, os.MkdirAll(pkgDir, 0o750))

	// 2. Create the malicious symlink INSIDE the package pointing OUT
	maliciousSymlink := filepath.Join(pkgDir, "malicious.yaml")
	require.NoError(t, os.Symlink(secretPath, maliciousSymlink))

	// Add a valid baseline file to the package
	validFile := filepath.Join(pkgDir, "valid.yaml")
	validContent := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: valid\n"
	require.NoError(t, os.WriteFile(validFile, []byte(validContent), 0o600))

	// 3. Execution: the runner refuses the package before the kio.LocalPackageReader starts,
	// so the processor never runs.
	err := ExecuteStandardPipeline(context.Background(), StandardRunnerConfig{PackagePath: pkgDir},
		funcProcessor(func(context.Context, *framework.ResourceList) error {
			t.Error("processor ran on a package with a symlink")

			return nil
		}))

	// 4. Verification: We expect a specific security violation error
	require.Error(t, err)
	assert.Contains(t, err.Error(), "security violation",
		"The framework must reject packages containing symbolic links")
	assert.Contains(t, err.Error(), "malicious.yaml")
}
