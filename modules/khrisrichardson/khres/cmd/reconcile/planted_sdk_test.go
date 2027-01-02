// Copyright 2027 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// A reconcile of generated Go code is controlled where the workspace records the SDK that
// generates it, and where that can't be read, which the controls then report.
func TestReconciledControls(t *testing.T) {
	for name, tc := range map[string]struct {
		config string
		want   bool
	}{
		"no SDK":      {"[modules.a]\nsource = \"a\"\n", false},
		"another SDK": {"[sdks.python]\nmodule = \"python-sdk\"\n", false},
		"the SDK":     {"[sdks.go]\nmodule = \"go-sdk\"\n", true},
		"unreadable":  {"[", true},
	} {
		if got := len(reconciledControls(tc.config)) > 0; got != tc.want {
			t.Errorf("%s: controlled %t, want %t", name, got, tc.want)
		}
	}
}
