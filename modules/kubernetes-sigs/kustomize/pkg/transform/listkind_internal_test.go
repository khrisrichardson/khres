// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// listTransformer is a Transformer whose source is a list of versions.
type listTransformer struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name        string            `json:"name"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Source string `json:"source"`
}

func (t *listTransformer) GetName() string { return t.Metadata.Name }

// Default fills in the source from the name.
func (t *listTransformer) Default() error {
	if t.Source == "" {
		t.Source = t.Metadata.Name
	}

	return nil
}

// Validate reports a source with no package after the host.
func (t *listTransformer) Validate() error {
	if t.Source == "https://example.invalid/" {
		return errors.New("spec.source: names no package")
	}

	return nil
}

// listCRD defines listTransformer's kind, whose source is an https URL.
const listCRD = `spec:
  group: example.invalid
  names:
    kind: Transformer
  versions:
  - name: v1
    schema:
      openAPIV3Schema:
        type: object
        properties:
          source:
            type: string
            pattern: ^https://
`

// testListKind is a ListKind whose engines target what their Transformer does:
// the file a.yaml.
func testListKind() *Kind {
	return NewListKind(ListKind[*listTransformer, string]{
		APIVersion: kindAPIVersion,
		CRD:        listCRD,
		New: func(t *listTransformer, idx *krm.Index) *ListEngine[string] {
			return NewListEngine(t.Source, &BaseEngine[string]{
				Name: t.Source, Index: idx, Selectors: []krm.TargetSelector{{Path: "a.yaml"}},
			}, nil, nil)
		},
		Virtual: func(setterURL string) *listTransformer {
			t := &listTransformer{}
			t.Metadata.Name = setterURL

			return t
		},
	})
}

// An explicit Transformer's engine writes the setters that name the resource,
// and targets what the Transformer does.
func TestNewListKind_Explicit(t *testing.T) {
	item := yaml.MustParse("apiVersion: " + kindAPIVersion + "\nkind: Transformer\n" +
		"metadata:\n  name: pinned\nsource: https://example.invalid/a\n")
	e, ok := testListKind().Explicit(&framework.ResourceList{}, item, krm.NewIndex(nil))
	require.True(t, ok)

	le, isList := e.(*ListEngine[string])
	require.True(t, isList, "got %T", e)
	assert.Equal(t, []string{"pinned"}, le.Base.Setters)
	assert.Equal(t, "https://example.invalid/a", le.Base.Name)
	assert.NotEmpty(t, le.Base.Selectors)
}

// An explicit Transformer that k.CRD refuses, or any without one, gets no engine,
// and an error result says why.
func TestNewListKind_ExplicitRefused(t *testing.T) {
	k, without := testListKind(), testListKind()
	without.CRD = ""

	for source, want := range map[string]string{
		"http://example.invalid/a":  "source in body should match",
		"https://example.invalid/a": "no CustomResourceDefinition",
	} {
		loader := k
		if strings.HasPrefix(source, "https") {
			loader = without
		}

		rl := &framework.ResourceList{}
		_, ok := loader.Explicit(rl, yaml.MustParse("apiVersion: "+kindAPIVersion+
			"\nkind: Transformer\nmetadata:\n  name: pinned\nsource: "+source+"\n"), krm.NewIndex(nil))
		require.False(t, ok, source)
		require.Len(t, rl.Results, 1)
		assert.Contains(t, rl.Results[0].Message, want)
	}
}

// A discovered source's engine has its Transformer's defaults, targets only the
// files its setters are in, under the setter's URL, and a setter whose
// Transformer is invalid fails with its validation's error.
func TestNewListKind_Discovered(t *testing.T) {
	k := testListKind()
	e, key, err := k.Discovered("https://example.invalid/a", krm.NewIndex(nil))
	require.NoError(t, err)
	assert.Equal(t, "https://example.invalid/a", key)

	le, isList := e.(*ListEngine[string])
	require.True(t, isList, "got %T", e)
	assert.Empty(t, le.Base.Selectors)
	assert.Empty(t, le.Base.Setters)
	assert.Equal(t, "https://example.invalid/a", le.Base.Name, "the source the name defaulted")

	_, _, err = k.Discovered("https://example.invalid/", krm.NewIndex(nil))
	assert.EqualError(t, err, "spec.source: names no package")
}

// ListerOf gives the lister an option names, and the default without one.
func TestListerOf(t *testing.T) {
	assert.Equal(t, "default", ListerOf("default", nil))
	assert.Equal(t, "fake", ListerOf("default", []Option[string]{WithLister("fake")}))
}

// HostSetter matches a setter that names a path on one of its hosts, with or
// without a scheme, and no other.
func TestHostSetter(t *testing.T) {
	re := HostSetter([]string{"a.example", "b.example"})
	for setter, want := range map[string]bool{
		"${https://a.example/x}": true,
		"${http://b.example/x}":  true,
		"${a.example/x?name}":    true,
		"${https://a.example}":   false,
		"${https://axexample/x}": false,
		"${https://c.example/x}": false,
	} {
		assert.Equal(t, want, re.FindString(setter) == setter, setter)
	}
}
