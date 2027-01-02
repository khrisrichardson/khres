// Copyright 2027 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// A reconcile of generated Go code is judged where the workspace records the SDK that generates
// it. Where it records none, or can't be read, the check could not run.
func TestRecordsGo(t *testing.T) {
	for name, tc := range map[string]struct{ config, says string }{
		"no SDK":      {"[modules.a]\nsource = \"a\"\n", "records no Go SDK"},
		"another SDK": {"[sdks.python]\nmodule = \"python-sdk\"\n", "records no Go SDK"},
		"the SDK":     {"[sdks.go]\nmodule = \"go-sdk\"\n", ""},
		"unreadable":  {"[", "toml"},
	} {
		err := recordsGo(tc.config)
		if (err == nil) != (tc.says == "") || err != nil && !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: recordsGo = %v, want an error with %q", name, err, tc.says)
		}
	}
}
