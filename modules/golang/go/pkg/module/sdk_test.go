// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declared"
)

// Importing the package registers GoSDK as the declaration of the Go SDK's
// generator, which the engine then finds by the SDK's name.
func TestGoSDKRegistered(t *testing.T) {
	if err := declared.RefusedBuiltins(); err != nil {
		t.Fatal(err)
	}

	if got, ok := declared.Builtins()[sdk]; !ok || !reflect.DeepEqual(got, GoSDK) {
		t.Errorf("Builtins()[%s] = %v, %v, want GoSDK", sdk, got, ok)
	}
}
