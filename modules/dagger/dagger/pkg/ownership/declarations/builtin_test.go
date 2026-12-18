// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
)

// RegisterBuiltin registers an SDK by its name; Builtins returns it, and
// builtCode what its modules are built from.
func TestRegisterBuiltin(t *testing.T) {
	const sdk = "x-sdk"

	t.Cleanup(func() { delete(builtins, sdk) })

	RegisterBuiltin(sdk, &goRegistered)

	if err := RefusedBuiltins(); err != nil {
		t.Fatal(err)
	}

	if got := Builtins()[sdk]; !reflect.DeepEqual(got, goRegistered) {
		t.Errorf("Builtins()[%s] = %v, want %v", sdk, got, goRegistered)
	}

	if got := builtCode(); !slices.Equal(got, goRegistered.Code) {
		t.Errorf("builtCode = %q, want %q", got, goRegistered.Code)
	}
}

// RegisterBuiltin refuses a name that is no SDK's, a generator that writes
// nothing or to no path, modules built from nothing, and an SDK registered
// twice; RefusedBuiltins reports each it refused.
func TestRegisterBuiltinRefuses(t *testing.T) {
	noPath := declaration.Files{Outputs: []declaration.Output{{Kind: declaration.Exclusive}}}

	for _, tc := range []struct {
		name, sdk  string
		registered SDK
		want       string
	}{
		{"no name", "", goRegistered, "is not the name of an SDK"},
		{"not a name", "Go SDK", goRegistered, "is not the name of an SDK"},
		{"writes nothing", "z", SDK{Code: goRegistered.Code}, "declares nothing it writes"},
		{
			"writes to no path", "z",
			SDK{Generator: noPath, Code: goRegistered.Code},
			"an output of no path",
		},
		{"built from nothing", "z", SDK{Generator: goSDK}, "are built from nothing"},
		{"twice", "y", goRegistered, "registered twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := map[string]SDK{"y": goRegistered}

			err := addBuiltin(r, tc.sdk, &tc.registered)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("addBuiltin = %v, want %q", err, tc.want)
			}
		})
	}

	refused := refusedBuiltins

	t.Cleanup(func() { refusedBuiltins = refused })

	RegisterBuiltin("", &goRegistered)

	if err := RefusedBuiltins(); err == nil {
		t.Error("RefusedBuiltins = nil, want the refused registration")
	}
}
