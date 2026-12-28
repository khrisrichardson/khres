// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"reflect"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
)

// Importing the package registers GoSDK as the declaration of the Go SDK's
// generator, and PackageFiles as what a module written with it is built from,
// which the engine then finds by the SDK's name; the stand-in among them is
// registered too, so the engine finds the files a module embeds.
func TestGoSDKRegistered(t *testing.T) {
	if err := declarations.RefusedBuiltins(); err != nil {
		t.Fatal(err)
	}

	want := declarations.SDK{Generator: model.Files(GoSDK), Code: PackageFiles}

	got, ok := declarations.Builtins()[sdk]
	if got.Outside == nil {
		t.Errorf("Builtins()[%s] does not say what is outside a module", sdk)
	}

	// Two functions do not compare equal.
	got.Outside = nil

	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("Builtins()[%s] = %v, %v, want GoSDK and PackageFiles", sdk, got, ok)
	}

	if err := discovery.Unregistered(PackageFiles); err != nil {
		t.Error(err)
	}
}
