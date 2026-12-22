// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
)

// goSources are the Go files a check of Go reads.
const goSources = "**/*.go"

// networkChecks keeps the checks whose Files say Network, sorted, and leaves
// out one that only reads files or the Git history.
func TestNetworkChecks(t *testing.T) {
	got := networkChecks(ownership.Declarations{
		"vuln-validate/packages": {Inputs: model.YAMLFiles, Network: true},
		"cosign-validate/sigs":   {Network: true},
		"git-validate/history":   {History: true},
		goTest:                   {Inputs: []string{goSources}},
	})

	want := []string{"cosign-validate/sigs", "vuln-validate/packages"}
	if !slices.Equal(got, want) {
		t.Errorf("networkChecks = %v, want %v", got, want)
	}
}
