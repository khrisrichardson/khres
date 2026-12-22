// A tool: a Ctr, New taking a prefix of (source, path, args) after a context,
// Pinned and WithCtr, and a generator that writes its own directory.
package main

import (
	"context"
	"dagger/gofumpt/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
)

var bindingsFiles = declaration.Files{}

type Gofumpt struct{ Ctr *dagger.Container }

func New(ctx context.Context, source *dagger.Directory, path string, args []string) (*Gofumpt, error) {
	return nil, nil
}

func (*Gofumpt) Pinned() (string, error) { return "", nil }

func (m *Gofumpt) WithCtr(ctr *dagger.Container) *Gofumpt { return m }

// Bindings regenerates the bindings.
// +generate
func (m *Gofumpt) Bindings(ctx context.Context, ws *dagger.Workspace) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, bindingsFiles, &cs, &err)

	return bindingsFiles.WithDaggerModuleFile(ctx, ws, "commands.gen.go", nil)
}
