// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/sigstore/cosign/pkg/policy"
)

// TestArchive checks that a CodeRabbit release directory passes only under a
// rule that skips it, and fails, saying what to do, under none or one that
// names a signer.
func TestArchive(t *testing.T) {
	const source = "cli.coderabbit.ai/releases"
	for name, tc := range map[string]struct {
		rules string
		want  string
	}{
		"skipped": {rules: "- image: " + source + "\n  skip: true\n"},
		"no rule": {
			rules: "- image: github.com/koalaman/shellcheck\n  skip: true\n",
			want:  "add one skipping it",
		},
		"signer": {
			rules: "- image: " + source + "\n  keyless:\n    issuer: https://example.com\n" +
				"    subject: someone\n",
			want: "must skip it",
		},
	} {
		t.Run(name, func(t *testing.T) {
			rules, _, err := policy.Parse("apiVersion: v1alpha1\nkind: ImageVerificationConfig\n" +
				"rules:\n" + tc.rules)
			if err != nil {
				t.Fatal(err)
			}

			err = archive(rules, source)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("archive() = %v; want nil", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("archive() = %v; want an error saying %q", err, tc.want)
			}
		})
	}
}
