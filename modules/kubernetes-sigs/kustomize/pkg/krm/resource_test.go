// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// widget is a resource whose Default fills in Size.
type widget struct {
	APIVersion, Kind, Name string

	Size int
}

func (w *widget) GetName() string     { return w.Name }
func (w *widget) SetName(name string) { w.Name = name }

func (w *widget) SetGroupVersionKind(gvk schema.GroupVersionKind) {
	w.APIVersion, w.Kind = gvk.GroupVersion().String(), gvk.Kind
}

func (w *widget) Default() error {
	if w.Size == 0 {
		w.Size = 1
	}

	return nil
}

// widgetGVK is the kind of a widget.
var widgetGVK = GVK{Group: "example.com", Version: "v1", Kind: "Widget"}

// NewResource names the resource, sets its kind and fills in its defaults.
func TestNewResource(t *testing.T) {
	w := NewResource[widget](widgetGVK, "w")
	assert.Equal(t, "example.com/v1", w.APIVersion)
	assert.Equal(t, "Widget", w.Kind)
	assert.Equal(t, "w", w.Name)
	assert.Equal(t, 1, w.Size)
}

// widgetCRD is the CustomResourceDefinition of a widget.
const widgetCRD = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: widgets.example.com
spec:
  group: example.com
  names:
    kind: Widget
    plural: widgets
  scope: Namespaced
  versions:
  - name: v1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          size:
            type: integer
`

// Schema reads the kind's schema out of its CRD, and fails for a kind it lacks.
func TestSchema(t *testing.T) {
	s, err := Schema(widgetGVK, widgetCRD)
	require.NoError(t, err)
	assert.Contains(t, s.Properties, "size")

	_, err = Schema(GVK{Group: "example.com", Version: "v1", Kind: "Gadget"}, widgetCRD)
	assert.ErrorContains(t, err, "parsing Gadget schema")
}

// DefaultTargets keeps the targets given, and with none selects every resource.
func TestDefaultTargets(t *testing.T) {
	assert.Equal(t, []TargetSelector{{}}, DefaultTargets(nil))

	given := []TargetSelector{{Path: "a.yaml"}}
	assert.Equal(t, given, DefaultTargets(given))
}
