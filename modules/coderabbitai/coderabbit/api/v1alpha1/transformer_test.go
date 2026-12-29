// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api/v1alpha1"
)

// cli is the release URL the tests name.
const cli = v1alpha1.Releases + "/latest/coderabbit-linux-x64.zip"

// Default takes the archive from the name, and Validate refuses a Transformer
// whose name gives none.
func TestDefaultValidate(t *testing.T) {
	tr := v1alpha1.NewVirtualTransformer(cli)
	if err := tr.Default(); err != nil {
		t.Fatal(err)
	}

	if r := tr.Spec.Release; r.URL != cli || r.Archive != "coderabbit-linux-x64.zip" {
		t.Errorf("Default left release %+v", r)
	}

	if err := tr.Validate(); err != nil {
		t.Errorf("Validate = %v, want nil", err)
	}

	bad := v1alpha1.NewVirtualTransformer(v1alpha1.Releases + "/latest/VERSION")

	_ = bad.Default()
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "spec.release.archive") {
		t.Errorf("Validate = %v, want an error about spec.release.archive", err)
	}
}
