// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
)

// codeqlActions is a check another workflow may cover.
const codeqlActions = "codeql-action-validate/actions"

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

// uncovered leaves out each check the repository names as covered by another
// workflow, network or not, and keeps every other.
func TestUncovered(t *testing.T) {
	checks := ownership.Declarations{
		codeqlActions:                {Inputs: []string{".github/**"}},
		"betterleaks-validate/leaks": {Network: true},
		goTest:                       {Inputs: []string{goSources}},
	}

	covered := []string{codeqlActions, "betterleaks-validate/leaks"}
	if err := uncovered(checks, covered); err != nil {
		t.Fatal(err)
	}

	if _, ok := checks[goTest]; len(checks) != 1 || !ok {
		t.Errorf("uncovered left %v, want go-validate/test alone", slices.Collect(maps.Keys(checks)))
	}
}

// uncovered fails on a name that is no check, such as one renamed since the
// repository named it.
func TestUncoveredNoCheck(t *testing.T) {
	checks := ownership.Declarations{goTest: {}}

	err := uncovered(checks, []string{codeqlActions})
	if err == nil || !strings.Contains(err.Error(), codeqlActions) {
		t.Errorf("uncovered = %v, want an error naming the name that is no check", err)
	}
}
