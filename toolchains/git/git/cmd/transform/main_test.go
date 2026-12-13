// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/git/git/internal/gittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// TestMain_UpdatesPackageFromLocalRepo runs main in-process on a package directory whose
// explicit Transformer points at a local repository, and checks the files written back.
// main registers klog's flags on the global flag set, so it can run only once per process.
func TestMain_UpdatesPackageFromLocalRepo(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	c2 := r.Commit("two")
	r.LightweightTag("v0.9.0", c1)
	tagObject := r.AnnotatedTag("v1.0.0", c2)
	require.NotEqual(t, c2, tagObject)

	pkg := t.TempDir()
	results := filepath.Join(t.TempDir(), "results")
	writeFile(t, filepath.Join(pkg, "transformer.yaml"), `apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: local
spec:
  gitRepository:
    url: `+r.URL()+`
  paths:
  - data.version
  targets:
  - name: app
`)
	writeFile(t, filepath.Join(pkg, "cm.yaml"), `apiVersion: v1
kind: ConfigMap
metadata:
  name: app
data:
  version: unset
  sha: old # kpt-set: ${local?ref/hash/string}
`)

	oldArgs := os.Args

	t.Cleanup(func() { os.Args = oldArgs })

	os.Args = []string{"transform", "--results-dir", results, pkg}

	main()

	out, err := os.ReadFile(filepath.Clean(filepath.Join(pkg, "cm.yaml")))
	require.NoError(t, err)
	node, err := yaml.Parse(string(out))
	require.NoError(t, err)

	data := node.GetDataMap()
	assert.Equal(t, "v1.0.0", data["version"])
	assert.Equal(t, c2.String(), data["sha"], "the tagged commit, not tag object %s", tagObject)

	report, err := os.ReadFile(filepath.Clean(filepath.Join(results, "results.yaml")))
	require.NoError(t, err)
	assert.Contains(t, string(report), "updated to v1.0.0")
	assert.Contains(t, string(report), "cm.yaml")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
