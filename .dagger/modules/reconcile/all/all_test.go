// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package all_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"

	"dagger/reconcile/all"
)

// Each check is one any place can list, and says what of Dagger's it needs.
func TestChecks(t *testing.T) {
	listed := all.Checks()
	names := make([]string, 0, len(listed))

	for _, check := range listed {
		names = append(names, check.Name)

		_, err := check.JudgeIn(t.Context(), checks.Place{})
		if err == nil || !strings.HasPrefix(err.Error(), "it needs Dagger's list of ") {
			t.Errorf("%s: JudgeIn = %v, want what it needs", check.Name, err)
		}
	}

	want := []string{"reconcile conflicts", "reconcile marks", "reconcile paths", "reconcile skips"}
	if !slices.Equal(names, want) {
		t.Errorf("Checks = %q, want %q", names, want)
	}
}
