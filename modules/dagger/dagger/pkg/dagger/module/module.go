// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package module reads the identity of the Dagger module a function runs in,
// for a first-party check's receipt, which names the check's own code as the
// version of what judged, as the outcome package's convention says.
//
// It rests on Dagger's CurrentModule.
package module

import (
	"context"

	"dagger.io/dagger/core"
)

// Version returns the version a first-party check's receipt names: the
// digest of the source of the module the calling function runs in, as Dagger
// loaded it, which changes whenever the code that judges does.
func Version(ctx context.Context) (string, error) {
	return core.NewCurrentModule().Source().Digest(ctx)
}
