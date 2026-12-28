// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// Holds finds an ImageVerificationConfig by its apiVersion and kind, in any
// document of a file, and nothing in a file of another kind or version.
func TestHolds(t *testing.T) {
	for _, tc := range []struct {
		name, contents string
		want           bool
	}{
		{"the policy", "apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules: []\n", true},
		{
			"a later document",
			"apiVersion: v1alpha1\nkind: Other\n---\n" +
				"apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules: []\n",
			true,
		},
		{"another version", "apiVersion: v1alpha2\nkind: ImageVerificationConfig\n", false},
		{"another kind", "apiVersion: v1alpha1\nkind: Other\nrules: []\n", false},
		{"no document", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := policy.Holds(tc.contents)
			if err != nil {
				t.Fatal(err)
			}

			if got != tc.want {
				t.Errorf("Holds = %v, want %v", got, tc.want)
			}
		})
	}

	if _, err := policy.Holds("kind: [\n"); err == nil {
		t.Error("Holds of a file that is no YAML succeeded")
	}
}
