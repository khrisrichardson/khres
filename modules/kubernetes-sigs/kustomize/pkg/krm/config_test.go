// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// checked is a config whose Validate rejects an empty Value.
type checked struct {
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	Metadata   map[string]any `json:"metadata"`
	Value      string         `json:"value"`
}

func (c *checked) Validate() error {
	if c.Value == "" {
		return errors.New("value: must be set")
	}

	return nil
}

func TestLoadConfig(t *testing.T) {
	rl := &framework.ResourceList{}

	good := &checked{}
	require.True(t, LoadConfig(rl, yaml.MustParse("value: x\n"), good))
	assert.Equal(t, "x", good.Value)
	assert.Empty(t, rl.Results)

	bad := yaml.MustParse(`apiVersion: example.dev/v1
kind: Transformer
metadata:
  name: bad
  annotations:
    config.kubernetes.io/path: t.yaml
`)
	require.False(t, LoadConfig(rl, bad, &checked{}))
	require.Len(t, rl.Results, 1)
	r := rl.Results[0]
	assert.Equal(t, framework.Error, r.Severity)
	assert.Contains(t, r.Message, `invalid Transformer "bad"`)
	assert.Contains(t, r.Message, "value: must be set")
	assert.Equal(t, "bad", r.ResourceRef.Name)
	assert.Equal(t, "example.dev/v1", r.ResourceRef.APIVersion)
	assert.Equal(t, "t.yaml", r.File.Path)
}

// A field the type does not have fails, as does a key given twice, rather than being left out.
func TestLoadConfigStrict(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{"value: x\nvalu: y\n", `unknown field "valu"`},
		{"value: x\nvalue: y\n", `"value" already set`},
	} {
		rl := &framework.ResourceList{}
		require.False(t, LoadConfig(rl, yaml.MustParse(tc.doc), &checked{}), tc.doc)
		require.Len(t, rl.Results, 1)
		assert.Contains(t, rl.Results[0].Message, tc.want)
	}
}
