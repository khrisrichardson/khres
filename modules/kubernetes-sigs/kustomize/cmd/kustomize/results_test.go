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

// A pin's result keeps the reason, detail and version its engine tags it
// with, beside its message, tidied as every message is.
func TestResultOf_Reason(t *testing.T) {
	got := resultOf(&framework.Result{
		Message:     "[" + pinA + "] updated to 1.1.0",
		Severity:    framework.Info,
		ResourceRef: &yaml.ResourceIdentifier{Name: pinA},
		Tags: map[string]string{
			"reason": "floor", "detail": "1.2.0, the newest", "source": pinA,
			"version": "1.1.0",
		},
	})

	want := Result{
		Message: "Updated to 1.1.0", Severity: "info", URL: pinA,
		Reason: "floor", Detail: "1.2.0, the newest", Source: pinA,
		Version: "1.1.0",
	}
	if got != want {
		t.Errorf("resultOf = %+v, want %+v", got, want)
	}
}
