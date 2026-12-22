// A tool with a check, a New that takes no source first, a source setter, no
// Pinned, and a generator that writes another module's files.
package main

import (
	"dagger/kustomize/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

var examplesFiles, pinsFiles = declaration.Files{}, declaration.Files{}

type Kustomize struct{ Ctr *dagger.Container } // want `Kustomize wraps a tool: a tool module has Pinned`

func New(args []string) *Kustomize { return nil } // want `New takes \(args\): a tool module's New takes a prefix of \(source, path, args\)`

func (m *Kustomize) WithSource(dir *dagger.Directory) *Kustomize { return m } // want `WithSource: a tool module takes its source through New`

func (m *Kustomize) WithCtr(ctr *dagger.Container) *Kustomize { return m }

// Examples fails.
// +check
func (m *Kustomize) Examples() error { return nil }

// Pins writes the examples.
// +generate
func (m *Kustomize) Pins(source *dagger.Directory) *dagger.Changeset {
	return &dagger.Changeset{}
}
