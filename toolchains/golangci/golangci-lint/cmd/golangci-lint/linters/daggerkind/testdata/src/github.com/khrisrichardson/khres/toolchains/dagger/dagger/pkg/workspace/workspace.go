// Package workspace stands in for the workspace library.
package workspace

import (
	"context"

	"dagger.io/dagger/core"
)

func WithModuleFile(ctx context.Context, ws *core.Workspace, name string, file *core.File) (*core.Changeset, error) {
	return nil, nil
}

func WithModuleDirectory(ctx context.Context, ws *core.Workspace, dir *core.Directory) (*core.Changeset, error) {
	return nil, nil
}

func Sources(ws *core.Workspace) *core.Directory { return nil }
