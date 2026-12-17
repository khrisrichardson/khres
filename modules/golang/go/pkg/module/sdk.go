// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"slices"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declared"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// sdk is the name dagger.toml records the Go SDK by, as [sdks.go].
const sdk = "go"

//nolint:gochecknoinits // an owner registers its SDK in init, as a database/sql driver does
func init() {
	declared.RegisterBuiltin(sdk, &declared.SDK{Generator: GoSDK, Code: PackageFiles})
}

// GoSDK is what the generator of Dagger's Go SDK, generate, reads and writes:
// it reads each Go module and the dagger.toml that records the Dagger modules
// among them, writes each Dagger module's SDK code and manifest whole, and
// tidies its go.mod and go.sum. The SDK's module is Dagger's, with no source
// in the workspace to declare it, so this package registers it with the
// declared package, with PackageFiles as what a module written with the SDK is
// built from: its Go files and modules, and the files they embed.
var GoSDK = workspace.Files{
	Inputs:        slices.Concat(workspace.ModuleFiles, workspace.GoModFiles),
	DaggerModules: true,
	Outputs: []workspace.Output{{
		Kind: workspace.Exclusive,
		Paths: []string{
			"**/dagger-module.toml", "**/dagger.gen.go", "**/dagger.dispatch.gen.go",
			"**/.dagger-generated.json", "**/internal/dagger/**",
		},
	}, {
		Kind: workspace.Shared, Paths: workspace.GoModFiles, Part: Tidy(),
	}},
}
