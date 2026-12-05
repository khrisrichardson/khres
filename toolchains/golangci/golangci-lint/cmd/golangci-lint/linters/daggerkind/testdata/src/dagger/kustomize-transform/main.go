// A transform module may take a source, and its generators write anywhere.
package main

import "dagger/kustomize-transform/internal/dagger"

type KustomizeTransform struct{}

func New(ws *dagger.Workspace, source *dagger.Directory) *KustomizeTransform { return nil }

// Examples writes the examples.
// +generate
func (*KustomizeTransform) Examples() *dagger.Changeset { return &dagger.Changeset{} }
