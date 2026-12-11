// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// networkChecks keeps the checks whose Files say Network, sorted, and leaves
// out one that only reads files or the Git history.
func TestNetworkChecks(t *testing.T) {
	got := networkChecks(ownership.Generators{
		"vuln-validate/packages": {Reads: []string{workspace.PinnedFiles}, Network: true},
		"cosign-validate/sigs":   {Network: true},
		"git-validate/history":   {History: true},
		"go-validate/test":       {Reads: workspace.GoPackages},
	})
	want := []string{"cosign-validate/sigs", "vuln-validate/packages"}
	if !slices.Equal(got, want) {
		t.Errorf("networkChecks = %v, want %v", got, want)
	}
}
