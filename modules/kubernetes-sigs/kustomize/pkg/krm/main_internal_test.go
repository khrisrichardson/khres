// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

const resourceList = `apiVersion: config.kubernetes.io/v1
kind: ResourceList
functionConfig:
  apiVersion: example.dev/v1
  kind: Transformer
  metadata:
    name: pin
items:
- apiVersion: v1
  kind: ConfigMap
  metadata:
    name: app
  data:
    version: old
`

// The processor sees the functionConfig among the items, and the output holds only the items.
func TestExecuteFunction(t *testing.T) {
	var seen []string

	p := funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		for _, item := range rl.Items {
			seen = append(seen, item.GetKind())
			if item.GetKind() == "ConfigMap" {
				if err := item.PipeE(yaml.SetField("data",
					yaml.NewMapRNode(&map[string]string{"version": "new"}))); err != nil {
					return fmt.Errorf("set the data: %w", err)
				}
			}
		}

		return nil
	})

	var out bytes.Buffer
	require.NoError(t, ExecuteFunction(context.Background(), strings.NewReader(resourceList), &out, p))

	assert.Equal(t, []string{"ConfigMap", "Transformer"}, seen)
	assert.Contains(t, out.String(), "version: new")
	assert.Contains(t, out.String(), "kind: ResourceList")

	rl, err := yaml.Parse(out.String())
	require.NoError(t, err)
	got, err := rl.Pipe(yaml.Lookup("items"))
	require.NoError(t, err)
	elems, err := got.Elements()
	require.NoError(t, err)
	require.Len(t, elems, 1)
	assert.Equal(t, "ConfigMap", elems[0].GetKind())
}

// Without a functionConfig the items are processed as they are.
func TestExecuteFunction_NoFunctionConfig(t *testing.T) {
	in := "apiVersion: config.kubernetes.io/v1\nkind: ResourceList\nitems:\n" +
		"- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: app\n"
	n := 0
	p := funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		n = len(rl.Items)

		return nil
	})

	var out bytes.Buffer
	require.NoError(t, ExecuteFunction(context.Background(), strings.NewReader(in), &out, p))
	assert.Equal(t, 1, n)
}

// hostClaimer claims the setters on one host.
type hostClaimer string

func (h hostClaimer) Claims(setter string) bool {
	return strings.HasPrefix(setter, "https://"+string(h)+"/")
}

func TestClaimed(t *testing.T) {
	in := strings.NewReader("https://github.com/a/b.git\nregistry.k8s.io/pause\n" +
		"https://github.com/c/d/releases/latest/download/x\n")

	var out bytes.Buffer
	require.NoError(t, Claimed(in, &out, hostClaimer("github.com")))
	assert.Equal(t, "https://github.com/a/b.git\n"+
		"https://github.com/c/d/releases/latest/download/x\n", out.String())
}
