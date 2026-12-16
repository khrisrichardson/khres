// Package discover stands in for the discovery library.
package discover

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// Resolved stands in for reading the workspace through f.
func Resolved(ctx context.Context, ws *core.Workspace, f workspace.Files) (*core.Directory, error) {
	return nil, nil
}
