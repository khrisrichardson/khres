// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package document

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

// FieldOfKind masks the field in a document of its apiVersion and kind alone,
// leaving a document of another kind, or another version of the kind, as it
// is.
func TestFieldOfKind(t *testing.T) {
	const contents = `apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
- image: a
---
apiVersion: v1alpha2
kind: ImageVerificationConfig
rules:
- image: b
---
apiVersion: v1alpha1
kind: Other
rules:
- image: c
`

	got, err := FieldOfKind("v1alpha1", "ImageVerificationConfig", "rules").Mask(contents)
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Replace(contents, "rules:\n- image: a\n", "rules: "+declaration.Owned+"\n", 1)
	if got.Text != want {
		t.Errorf("Mask text = %q, want %q", got.Text, want)
	}

	if len(got.Values) != 1 || got.Values[0].Name != "rules" {
		t.Errorf("Mask values = %v, want the rules of the first document alone", got.Values)
	}

	if _, err := fieldOfKind.Part("v1alpha1", "ImageVerificationConfig").Mask(contents); err == nil {
		t.Error("Mask of a FieldOfKind that names no key succeeded")
	}
}

// FieldOfKind is registered by this package's import path and its name.
func TestFieldOfKindRegistered(t *testing.T) {
	if err := declaration.RefusedParts(); err != nil {
		t.Fatal(err)
	}

	key := declaration.PartKey{
		ImportPath: "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/document",
		Name:       "FieldOfKind",
	}
	if _, ok := declaration.RegisteredPart(key); !ok {
		t.Errorf("%s is not registered", key)
	}
}
