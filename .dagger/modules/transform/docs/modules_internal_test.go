// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package docs

import "testing"

func TestDescribedBy(t *testing.T) {
	// REUSE-IgnoreStart
	const header = "\n// Copyright 2026 Example\n// SPDX-License-Identifier: Apache-2.0\n"
	// REUSE-IgnoreEnd

	got, err := describedBy("main.go", "// Package main is a Dagger module for conform, the policy\n"+
		"// enforcer.\n//\n// More.\npackage main\n"+header)
	if want := "A Dagger module for conform, the policy enforcer"; err != nil || got != want {
		t.Errorf("describedBy() = %q, %v; want %q", got, err, want)
	}

	for why, contents := range map[string]string{
		"no package doc":     "package main\n",
		"another summary":    "// Package main holds the checks.\npackage main\n",
		"a header for a doc": header[1:] + "package main\n",
	} {
		if got, err := describedBy("main.go", contents); err == nil {
			t.Errorf("describedBy read %s as %q", why, got)
		}
	}
}
