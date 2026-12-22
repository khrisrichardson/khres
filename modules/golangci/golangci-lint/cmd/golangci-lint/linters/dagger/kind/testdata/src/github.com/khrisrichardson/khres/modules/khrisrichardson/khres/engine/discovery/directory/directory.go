// Package directory stands in for the Dagger adapter of the discovery library.
package directory

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

// Resolved stands in for reading the workspace through f.
func Resolved(ctx context.Context, ws *core.Workspace, f declaration.Files) (*core.Directory, error) {
	return nil, nil
}
