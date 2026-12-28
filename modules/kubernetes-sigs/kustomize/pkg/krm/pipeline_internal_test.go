// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// funcProcessor adapts a function to TransformerProcessor.
type funcProcessor func(ctx context.Context, rl *framework.ResourceList) error

func (f funcProcessor) Process(ctx context.Context, rl *framework.ResourceList) error {
	return f(ctx, rl)
}

func writePackage(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}

	return dir
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)

	return string(data)
}

func TestExecuteStandardPipeline_WritesMutationsBack(t *testing.T) {
	pkg := writePackage(t, map[string]string{
		fileCM: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cm\ndata:\n  v: \"1\"\n",
	})

	proc := funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		require.Len(t, rl.Items, 1)

		return rl.Items[0].PipeE(yaml.Lookup("data"), yaml.SetField("v", yaml.NewStringRNode("2")))
	})

	require.NoError(t, ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: pkg}, proc))

	got := readFile(t, filepath.Join(pkg, fileCM))
	assert.Contains(t, got, "v: \"2\"")
	assert.NotContains(t, got, "config.kubernetes.io/path", "reader annotations are stripped")
}

func TestExecuteStandardPipeline_ProcessorError(t *testing.T) {
	original := manifestCM
	pkg := writePackage(t, map[string]string{fileCM: original})
	results := filepath.Join(t.TempDir(), "results")

	proc := funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		rl.Results = append(rl.Results, &framework.Result{Message: "never written"})

		return errors.New("boom")
	})

	err := ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: pkg, ResultsDir: results}, proc)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
	assert.Equal(t, original, readFile(t, filepath.Join(pkg, fileCM)), "package untouched")
	assert.NoDirExists(t, results, "no results on failure")
}

func TestExecuteStandardPipeline_NoResultsNoFile(t *testing.T) {
	pkg := writePackage(t, map[string]string{
		fileCM: manifestCM,
	})
	results := filepath.Join(t.TempDir(), "results")

	noop := funcProcessor(func(context.Context, *framework.ResourceList) error { return nil })

	require.NoError(t, ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: pkg, ResultsDir: results}, noop))
	assert.NoDirExists(t, results)
}

func TestExecuteStandardPipeline_ResultsWriteFailureIsNotFatal(t *testing.T) {
	pkg := writePackage(t, map[string]string{
		fileCM: manifestCM,
	})
	// A regular file where the results directory should be makes MkdirAll fail.
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	proc := &stubProcessor{}
	err := ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: pkg, ResultsDir: filepath.Join(blocker, "results")}, proc)

	require.NoError(t, err)
	assert.True(t, proc.called)
}

func TestExecuteStandardPipeline_MissingPackage(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	noop := funcProcessor(func(context.Context, *framework.ResourceList) error { return nil })
	err := ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: missing}, noop)

	require.Error(t, err)
}

func TestWriteResults(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "results")
	res := framework.Results{
		{Message: "a", Severity: framework.Warning},
		{Message: "b", Severity: framework.Error},
	}

	require.NoError(t, writeResults(dir, res))

	info, err := os.Stat(filepath.Join(dir, "results.yaml"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	var got framework.Results
	require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(dir, "results.yaml"))), &got))
	require.Len(t, got, 2)
	assert.Equal(t, "a", got[0].Message)
	assert.Equal(t, framework.Error, got[1].Severity)
}

func TestWriteResults_FileWriteFails(t *testing.T) {
	dir := t.TempDir()
	// A directory named results.yaml makes WriteFile fail.
	require.NoError(t, os.Mkdir(filepath.Join(dir, "results.yaml"), 0o750))

	require.Error(t, writeResults(dir, framework.Results{{Message: "x"}}))
}

func TestPreFlightCheck(t *testing.T) {
	t.Run("clean nested package", func(t *testing.T) {
		pkg := writePackage(t, map[string]string{
			fileA:           manifestKindA,
			"sub/b.yaml":    "kind: B\n",
			"sub/deep/c.md": "notes\n",
		})
		assert.NoError(t, PreFlightCheck(pkg))
	})

	t.Run("symlinked directory", func(t *testing.T) {
		pkg := writePackage(t, map[string]string{fileA: manifestKindA})
		require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(pkg, "linkdir")))

		err := PreFlightCheck(pkg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "linkdir")
	})

	t.Run("dangling symlink", func(t *testing.T) {
		pkg := writePackage(t, map[string]string{fileA: manifestKindA})
		require.NoError(t, os.Symlink("/nonexistent/target", filepath.Join(pkg, "x.yaml")))

		err := PreFlightCheck(pkg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "security violation")
	})

	t.Run("missing path", func(t *testing.T) {
		err := PreFlightCheck(filepath.Join(t.TempDir(), "absent"))
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

// TestExecuteStandardPipeline_PreservesSequenceIndent checks that the pipeline
// keeps each file's own sequence style: a file the function does not change
// is written back as it was read, and a changed one keeps its indentation, so
// a pin update touches only the pinned value.
func TestExecuteStandardPipeline_PreservesSequenceIndent(t *testing.T) {
	const (
		wide = "# A comment.\nkind: Cluster\nname: demo\nversion: v1.0.0 # kpt-set: ${x}\npatches:\n" +
			"  - file: a.yaml\n  - file: b.yaml\n---\nkind: Workers\nmachines:\n  - one\n  - two\n"
		compact   = "kind: TimeSyncConfig\nntp:\n  servers:\n  - time.cloudflare.com\n"
		untouched = "kind: KubeSpanConfig\nlist:\n  - a\n  - b\n"
	)

	pkg := writePackage(t, map[string]string{
		"wide.yaml":      wide,
		"compact.yaml":   compact,
		"untouched.yaml": untouched,
	})

	proc := funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		for _, item := range rl.Items {
			if item.GetKind() == "Cluster" {
				// As a setter does: the value changes, its comment stays.
				version, err := item.Pipe(yaml.Lookup("version"))
				if err != nil {
					return fmt.Errorf("find the version: %w", err)
				}

				version.YNode().Value = "v1.1.0"
			}
		}

		return nil
	})

	require.NoError(t, ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: pkg}, proc))

	assert.Equal(t, strings.Replace(wide, "v1.0.0", "v1.1.0", 1),
		readFile(t, filepath.Join(pkg, "wide.yaml")))
	assert.Equal(t, compact, readFile(t, filepath.Join(pkg, "compact.yaml")))
	assert.Equal(t, untouched, readFile(t, filepath.Join(pkg, "untouched.yaml")))
}
