// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
)

// sdk is the name dagger.toml records the Go SDK by, as [sdks.go].
const sdk = "go"

// SDKModulePath is the module path of Dagger's Go SDK, which a module written
// with the SDK requires at the version of the engine it is generated for, so
// it moves only with the engine.
const SDKModulePath = "dagger.io/dagger"

//nolint:gochecknoinits // an owner registers its SDK in init, as a database/sql driver does
func init() {
	declarations.RegisterBuiltin(sdk, &declarations.SDK{
		Generator: model.Files(GoSDK), Code: PackageFiles, Outside: outside,
	})
}

// GoSDK is what the generator of Dagger's Go SDK, generate, reads and writes:
// it reads each Go module and the dagger.toml that records the Dagger modules
// among them, writes each Dagger module's SDK code and manifest whole, and
// tidies its go.mod and go.sum. The SDK's module is Dagger's, with no source
// in the workspace to declare it, so this package registers it with the
// declared package, with PackageFiles as what a module written with the SDK is
// built from in its directory: its Go files and modules, what else they are built
// from, and the files they embed. What it is built from elsewhere, the packages of its replaces, is
// read from the entrypoint the SDK generates.
var GoSDK = declaration.Files{
	Inputs:        slices.Concat(declaration.ModuleFiles, GoModFiles),
	DaggerModules: true,
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive,
		Paths: []string{
			"**/dagger-module.toml", "**/dagger.gen.go", "**/dagger.dispatch.gen.go",
			"**/.dagger-generated.json", "**/internal/dagger/**",
		},
	}, {
		Kind: declaration.Shared, Paths: GoModFiles, Part: Tidy(),
	}},
}
