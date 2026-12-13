// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import "testing"

// A Dagger module's Go module path is dagger/<name>; any other is not one.
func TestDaggerModuleName(t *testing.T) {
	for path, want := range map[string]string{
		"dagger/x-validate": "x-validate",
		"dagger/":           "",
		"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg": "",
		"daggerx/y": "",
	} {
		name, ok := DaggerModuleName(path)
		if name != want || ok != (want != "") {
			t.Errorf("DaggerModuleName(%q) = %q, %v; want %q", path, name, ok, want)
		}

		if got := (GoModule{Module: path}).Dagger(); got != (want != "") {
			t.Errorf("GoModule{%q}.Dagger() = %v", path, got)
		}
	}
}
