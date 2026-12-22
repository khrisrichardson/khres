// A module whose New takes no source wraps no tool, whatever its name, and
// its generators write what they declare.
package main

import (
	"dagger/kustomize-transform/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

var examplesFiles = declaration.Files{}

type KustomizeTransform struct{}

func New() *KustomizeTransform { return nil }

// Examples writes the examples.
// +generate
func (*KustomizeTransform) Examples() *dagger.Changeset { return &dagger.Changeset{} }
