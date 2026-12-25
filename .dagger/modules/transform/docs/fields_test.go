// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import (
	"slices"
	"strings"
	"testing"
)

// crd is a CRD in controller-gen's shape, with each kind of field.
const crd = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
spec:
  versions:
  - name: v1alpha1
    schema:
      openAPIV3Schema:
        properties:
          spec:
            properties:
              url:
                description: |-
                  URL is the repository
                  address.
                pattern: ^(https?|git)://.*$
                type: string
              order:
                description: Order is the order.
                enum: [ASC, DESC]
                type: string
              paths:
                description: Paths are the fields to set.
                items:
                  type: string
                type: array
              targets:
                description: Targets select resources.
                items:
                  properties:
                    name:
                      description: Name selects by name.
                      type: string
                  required: [name]
                  type: object
                type: array
`

func TestSpecFields(t *testing.T) {
	got, err := specFields(crd)
	if err != nil {
		t.Fatal(err)
	}

	want := "| `spec.order` | `ASC` or `DESC` | Order is the order. |\n" +
		"| `spec.paths` | list of strings | Paths are the fields to set. |\n" +
		"| `spec.targets` | list of objects | Targets select resources. |\n" +
		"| `spec.targets[].name` | string, required | Name selects by name. |\n" +
		"| `spec.url` | string matching `^(https?\\|git)://.*$` | URL is the repository address. |\n"
	if got := strings.Join(got, ""); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSharedRows(t *testing.T) {
	const x, z = "| x |\n", "| z |\n"

	got := sharedRows(map[string][]string{
		"b": {x, "| y |\n", z},
		"a": {z, "| w |\n", x},
		"c": {x, z},
	})
	if want := []string{z, x}; !slices.Equal(got, want) {
		t.Errorf("sharedRows = %q, want %q, in the first table's order", got, want)
	}

	if got := sharedRows(nil); got != nil {
		t.Errorf("sharedRows(nil) = %q, want none", got)
	}
}

func TestSpecFieldsUndocumented(t *testing.T) {
	_, err := specFields(strings.Replace(crd, "description: Name selects by name.\n", "", 1))
	if err == nil || !strings.Contains(err.Error(), "spec.targets[].name has no description") {
		t.Errorf("error = %v, want the undocumented field named", err)
	}
}
