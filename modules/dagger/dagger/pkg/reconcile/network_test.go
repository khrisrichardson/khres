// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"maps"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
)

// networkChecks keeps the checks whose Files say Network, sorted, and leaves
// out one that only reads files or the Git history.
func TestNetworkChecks(t *testing.T) {
	got := networkChecks(ownership.Declarations{
		"vuln-validate/packages": {Inputs: declaration.YAMLFiles, Network: true},
		"cosign-validate/sigs":   {Network: true},
		"git-validate/history":   {History: true},
		"go-validate/test":       {Inputs: []string{declaration.GoSources}},
	})

	want := []string{"cosign-validate/sigs", "vuln-validate/packages"}
	if !slices.Equal(got, want) {
		t.Errorf("networkChecks = %v, want %v", got, want)
	}
}

// uncovered leaves out a check another workflow covers, network or not, and
// keeps every other.
func TestUncovered(t *testing.T) {
	checks := ownership.Declarations{
		"codeql-action-validate/actions": {Inputs: []string{".github/**"}, Covered: true},
		"betterleaks-validate/leaks":     {Network: true, Covered: true},
		"go-validate/test":               {Inputs: []string{declaration.GoSources}},
	}
	uncovered(checks)

	if _, ok := checks["go-validate/test"]; len(checks) != 1 || !ok {
		t.Errorf("uncovered left %v, want go-validate/test alone", slices.Collect(maps.Keys(checks)))
	}
}
