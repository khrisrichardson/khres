// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/kube-openapi/pkg/validation/spec"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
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

// crd defines the kind of checked, whose value is one of x and nothing.
const crd = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
spec:
  group: example.dev
  names:
    kind: Transformer
  versions:
  - name: v1
    schema:
      openAPIV3Schema:
        type: object
        properties:
          value:
            type: string
            enum: [x, ""]
`

// typed is the type of a resource crd defines.
const typed = "apiVersion: example.dev/v1\nkind: Transformer\n"

// legacy is checked with a Schema method that fails, as a type whose schema moved to
// another package has.
type legacy checked

func (l *legacy) Validate() error { return (*checked)(l).Validate() }

func (*legacy) Schema() (*spec.Schema, error) { return nil, krm.ErrNoSchema }

// Load applies the schema of the CustomResourceDefinition it is given and no other, and
// fails without one, or with one that does not define the item's kind.
func TestLoad(t *testing.T) {
	for name, tc := range map[string]struct{ doc, crd, want string }{
		"valid":            {typed + "value: x\n", crd, ""},
		"schema":           {typed + "value: z\n", crd, "value in body should be one of"},
		"schema type":      {typed + "value: 5\n", crd, "must be of type string"},
		"both":             {typed + "value: ''\nmetadata: {}\n", crd, "value: must be set"},
		"no schema":        {typed + "value: x\n", "", "no CustomResourceDefinition"},
		"blank schema":     {typed + "value: x\n", " \n", "no CustomResourceDefinition"},
		"other definition": {typed + "value: x\n", "spec: {}\n", "does not define"},
		"other version": {
			"apiVersion: example.dev/v2\nkind: Transformer\nvalue: x\n", crd, "does not define",
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, api := range []any{&checked{}, &legacy{}} {
				err := krm.Load(yaml.MustParse(tc.doc), tc.crd, api)
				if tc.want == "" {
					require.NoError(t, err)

					continue
				}

				require.ErrorContains(t, err, tc.want)
			}
		})
	}

	loaded := &legacy{}
	require.NoError(t, krm.Load(yaml.MustParse(typed+"value: x\n"), crd, loaded))
	assert.Equal(t, "x", loaded.Value)
}

func TestLoadConfig(t *testing.T) {
	rl := &framework.ResourceList{}

	good := &checked{}
	require.True(t, krm.LoadConfig(rl, yaml.MustParse(typed+"value: x\n"), crd, good))
	assert.Equal(t, "x", good.Value)
	assert.Empty(t, rl.Results)

	bad := yaml.MustParse(`apiVersion: example.dev/v1
kind: Transformer
metadata:
  name: bad
  annotations:
    config.kubernetes.io/path: t.yaml
`)
	require.False(t, krm.LoadConfig(rl, bad, crd, &checked{}))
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
		require.False(t, krm.LoadConfig(rl, yaml.MustParse(typed+tc.doc), crd, &checked{}), tc.doc)
		require.Len(t, rl.Results, 1)
		assert.Contains(t, rl.Results[0].Message, tc.want)
	}
}
