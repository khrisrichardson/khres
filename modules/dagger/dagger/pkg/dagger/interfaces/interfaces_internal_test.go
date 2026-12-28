// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package interfaces

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
)

// TestTypeName checks how a list type is named: by its element, which ends in
// ! when it may not be null.
func TestTypeName(t *testing.T) {
	list := typeJSON{Optional: true}
	list.AsList = &struct {
		ElementTypeDef typeJSON `json:"elementTypeDef"`
	}{ElementTypeDef: typeJSON{Name: "String"}}

	if got := list.typ(); got != (compatibility.Type{Name: "[String!]", Optional: true}) {
		t.Errorf("typ() = %+v, want an optional [String!]", got)
	}
}
