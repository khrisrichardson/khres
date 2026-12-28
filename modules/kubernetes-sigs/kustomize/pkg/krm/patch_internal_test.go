// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// folded is a resource with a hand-wrapped folded scalar, which re-serializing
// writes on one line.
const folded = `apiVersion: v1
kind: ConfigMap
metadata:
  name: folded
data:
  note: >-
    a sentence wrapped
    by hand
`

// setValue returns a processor that sets the scalar at path in every resource
// that has it, in place, as a setter does.
func setValue(value string, path ...string) funcProcessor {
	return func(_ context.Context, rl *framework.ResourceList) error {
		for _, item := range rl.Items {
			node, err := item.Pipe(yaml.Lookup(path...))
			if err != nil {
				return fmt.Errorf("find the value: %w", err)
			}

			if node != nil {
				node.YNode().Value = value
			}
		}

		return nil
	}
}

func run(t *testing.T, pkg string, p TransformerProcessor) {
	t.Helper()
	require.NoError(t, ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: pkg}, p))
}

func TestExecuteStandardPipeline_LeavesUnchangedFilesAlone(t *testing.T) {
	pkg := writePackage(t, map[string]string{fileA: folded})
	old := time.Unix(1, 0)
	require.NoError(t, os.Chtimes(filepath.Join(pkg, fileA), old, old))

	run(t, pkg, setValue("x", "data", "absent"))

	info, err := os.Stat(filepath.Join(pkg, fileA))
	require.NoError(t, err)
	assert.Equal(t, old, info.ModTime(), "a file the function did not change is not written")
	assert.Equal(t, folded, readFile(t, filepath.Join(pkg, fileA)))
}

func TestExecuteStandardPipeline_PatchesValuesInPlace(t *testing.T) {
	// The value to change is in the last document, after a folded scalar and a
	// document holding only a comment, which takes no index, with a setter comment,
	// quoted in one place and plain in another.
	in := "---\n" + folded + "---\n# only a comment\n" + `---
apiVersion: v1
kind: ConfigMap
metadata:
  name: pinned
data:
  version: v1.14.7 # kpt-set: ${https://github.com/example/repo.git}
  quoted: "v1.14.7"
`
	pkg := writePackage(t, map[string]string{fileA: in})

	run(t, pkg, funcProcessor(func(ctx context.Context, rl *framework.ResourceList) error {
		if err := setValue("v1.15.0", "data", "version")(ctx, rl); err != nil {
			return err
		}

		return setValue("v1.15.0", "data", "quoted")(ctx, rl)
	}))

	want := "---\n" + folded + "---\n# only a comment\n" + `---
apiVersion: v1
kind: ConfigMap
metadata:
  name: pinned
data:
  version: v1.15.0 # kpt-set: ${https://github.com/example/repo.git}
  quoted: "v1.15.0"
`
	assert.Equal(t, want, readFile(t, filepath.Join(pkg, fileA)))
}

func TestExecuteStandardPipeline_RewritesStructuralChanges(t *testing.T) {
	pkg := writePackage(t, map[string]string{fileA: folded, fileCM: manifestCM})

	run(t, pkg, funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		for _, item := range rl.Items {
			if item.GetName() == "cm" {
				return item.PipeE(yaml.SetField("data", yaml.NewMapRNode(&map[string]string{"k": "v"})))
			}
		}

		return nil
	}))

	assert.Contains(t, readFile(t, filepath.Join(pkg, fileCM)), "k: v",
		"a field the function added is written by re-serializing the file")
	assert.Equal(t, folded, readFile(t, filepath.Join(pkg, fileA)),
		"the other file is left as written")
}

func TestExecuteStandardPipeline_SameValueWithoutItsTagIsNoChange(t *testing.T) {
	in := folded + "  pinned: v1.14.7 # kpt-set: ${https://github.com/example/repo.git}\n"
	pkg := writePackage(t, map[string]string{fileA: in})

	// A setter writes the value back as a new node, with no explicit tag.
	run(t, pkg, funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		node, err := rl.Items[0].Pipe(yaml.Lookup("data", "pinned"))
		if err != nil {
			return fmt.Errorf("find the value: %w", err)
		}

		*node.YNode() = yaml.Node{
			Kind: yaml.ScalarNode, Value: "v1.14.7", LineComment: node.YNode().LineComment,
			Line: node.YNode().Line, Column: node.YNode().Column,
		}

		return nil
	}))

	assert.Equal(t, in, readFile(t, filepath.Join(pkg, fileA)))
}
