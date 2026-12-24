// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// A CRD belongs beside the file that marks its API version, and one anywhere
// else is an error that names it.
func TestMisplaced(t *testing.T) {
	markers := []string{"api/v1/groupversion_info.go"}

	if err := misplaced([]string{"api/v1/", "api/v1/example.com_things.yaml"}, markers); err != nil {
		t.Errorf("got %v for a CRD beside its API version", err)
	}

	err := misplaced([]string{
		"api/v1/example.com_things.yaml",
		"config/crd/bases/", "config/crd/bases/example.com_things.yaml",
		"api/v2/example.com_things.yaml",
	}, markers)
	if err == nil {
		t.Fatal("got no error for CRDs elsewhere")
	}

	lines := strings.Split(err.Error(), "\n")
	if len(lines) != 2 ||
		!strings.Contains(lines[0], "wrote config/crd/bases/example.com_things.yaml,") ||
		!strings.Contains(lines[1], "wrote api/v2/example.com_things.yaml,") {
		t.Errorf("got %v, want an error for each of the two CRDs elsewhere", err)
	}
}
