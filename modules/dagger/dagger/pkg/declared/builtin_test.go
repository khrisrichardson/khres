// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// RegisterBuiltin registers a declaration by the name of its SDK, and
// Builtins returns it.
func TestRegisterBuiltin(t *testing.T) {
	const sdk = "x-sdk"

	t.Cleanup(func() { delete(builtins, sdk) })

	RegisterBuiltin(sdk, goSDK)

	if err := RefusedBuiltins(); err != nil {
		t.Fatal(err)
	}

	if got := Builtins()[sdk]; !reflect.DeepEqual(got, goSDK) {
		t.Errorf("Builtins()[%s] = %v, want %v", sdk, got, goSDK)
	}
}

// RegisterBuiltin refuses a name that is no SDK's, a declaration that writes
// nothing or to no path, and an SDK registered twice; RefusedBuiltins reports
// each it refused.
func TestRegisterBuiltinRefuses(t *testing.T) {
	noPath := workspace.Files{Outputs: []workspace.Output{{Kind: workspace.Exclusive}}}

	for _, tc := range []struct {
		name, sdk string
		files     workspace.Files
		want      string
	}{
		{"no name", "", goSDK, "is not the name of an SDK"},
		{"not a name", "Go SDK", goSDK, "is not the name of an SDK"},
		{"writes nothing", "y", workspace.Files{}, "declares nothing it writes"},
		{"writes to no path", "y", noPath, "an output of no path"},
		{"twice", "y", goSDK, "registered twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := map[string]workspace.Files{"y": goSDK}

			err := addBuiltin(r, tc.sdk, tc.files)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("addBuiltin = %v, want %q", err, tc.want)
			}
		})
	}

	refused := refusedBuiltins

	t.Cleanup(func() { refusedBuiltins = refused })

	RegisterBuiltin("", goSDK)

	if err := RefusedBuiltins(); err == nil {
		t.Error("RefusedBuiltins = nil, want the refused registration")
	}
}
