// A transform module may take a source, and its generators write anywhere.
package main

import (
	"dagger/kustomize-transform/internal/dagger"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
)

var examplesFiles = declaration.Files{}

type KustomizeTransform struct{}

func New(source *dagger.Directory) *KustomizeTransform { return nil }

// Examples writes the examples.
// +generate
func (*KustomizeTransform) Examples() *dagger.Changeset { return &dagger.Changeset{} }
