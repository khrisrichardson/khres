// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// pinA is the source of the pin in TestResultOf_Reason.
const pinA = "https://example.invalid/a"

// pinnedVersion is the version that pin moves to, or is current at.
const pinnedVersion = "1.1.0"

// A pin's result keeps the reason, detail and version its engine tags it
// with, beside its message as the engine wrote it.
func TestResultOf_Reason(t *testing.T) {
	got := resultOf(&framework.Result{
		Message:     "[" + pinA + "] updated to 1.1.0",
		Severity:    framework.Info,
		ResourceRef: &yaml.ResourceIdentifier{Name: pinA},
		Tags: map[string]string{
			"reason": "floor", "detail": "1.2.0, the newest", "source": pinA,
			"version": pinnedVersion,
		},
	})

	want := Result{
		Message: "[" + pinA + "] updated to 1.1.0", Severity: string(framework.Info), URL: pinA,
		Reason: "floor", Detail: "1.2.0, the newest", Source: pinA,
		Version: pinnedVersion,
	}
	if got != want {
		t.Errorf("resultOf = %+v, want %+v", got, want)
	}
}

// A message holding ": ", as a pin's held and release-age floor warnings do,
// comes through whole, with the URL of the engine the result refers to.
func TestResultOf_WholeMessage(t *testing.T) {
	for _, r := range []*framework.Result{{
		Message: "[" + pinA + "] held: 1.2.0, its newest version, was published " +
			"2026-12-10, after the release-age floor's cutoff",
		Severity:    framework.Warning,
		ResourceRef: &yaml.ResourceIdentifier{Name: pinA},
		Tags:        map[string]string{"reason": "held-floor", "source": pinA},
	}, {
		Message: "[" + pinA + "] 1.2.0 skips the release-age floor: 1.1.0, the newest " +
			"version published by its cutoff, has A, which 1.2.0 fixes",
		Severity:    framework.Warning,
		ResourceRef: &yaml.ResourceIdentifier{Name: pinA},
	}} {
		got := resultOf(r)
		if got.Message != r.Message || got.URL != pinA {
			t.Errorf("resultOf(%q) = %q at %q, want it whole at %q",
				r.Message, got.Message, got.URL, pinA)
		}
	}
}
