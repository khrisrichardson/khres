// Package workspace stands in for the workspace library.
package workspace

import (
	"context"

	"dagger.io/dagger/core"
)

func Sources(ws *core.Workspace) *core.Directory { return nil }

// Files stands in for what a check or generator declares it reads and writes.
type Files struct{ Inputs []string }

func (Files) Source(ws *core.Workspace) *core.Directory { return nil }

func (Files) WithDaggerModuleFile(ctx context.Context, ws *core.Workspace, name string, file *core.File) (*core.Changeset, error) {
	return nil, nil
}

func (Files) WithDaggerModuleDirectory(ctx context.Context, ws *core.Workspace, dir *core.Directory) (*core.Changeset, error) {
	return nil, nil
}
