// Package main is a Dagger module for the kustomize transformer, a KRM function
// that formats Kubernetes and kustomization manifests, and its generators.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/kustomize-transform/internal/dagger"
	"dagger/kustomize-transform/internal/dagger/clients/kustomize"
)

// KustomizeTransform builds the kustomize transformer KRM function and runs it over manifests.
type KustomizeTransform struct {
	// The repository, read from the workspace; the transformer builds from it.
	// +private
	Repo *dagger.Directory

	// Source is the directory of manifests the transformer runs over.
	Source *dagger.Directory
}

// New returns a KustomizeTransform that formats the given manifests, building the transformer
// from the workspace.
func New(
	// The workspace; the transformer builds its own binary from its sources there.
	ws *dagger.Workspace,
	// The manifests to format; the workspace when omitted.
	// +optional
	source *dagger.Directory,
) *KustomizeTransform {
	if source == nil {
		source = workspace.Sources(ws)
	}
	return &KustomizeTransform{
		Repo:   workspace.Repository(ws),
		Source: source,
	}
}

// Format lays out kustomization.yaml and resources.yaml files as kustomize does.
//
// The patches inside PatchTransformers included. Its stale check fails when one
// of them is not formatted.
// +generate
func (m *KustomizeTransform) Format(ctx context.Context) (*dagger.Changeset, error) {
	return m.Changes(ctx)
}

// Changes runs the transformer over the source's kustomization.yaml and
// resources.yaml files and returns what it changed, for review before it is
// applied. kustomize fn run writes back every file it reads, with its own
// indentation, so the function sees only the files it formats.
func (m *KustomizeTransform) Changes(ctx context.Context) (*dagger.Changeset, error) {
	owned := m.Source.Filter(dagger.DirectoryFilterOpts{
		Include: []string{"**/kustomization.yaml", "**/resources.yaml"},
	})
	dir, err := workspace.ModuleDir(ctx)
	if err != nil {
		return nil, err
	}
	project, ok := workspace.Project(dir)
	if !ok {
		return nil, fmt.Errorf("%s is in no project", dir)
	}
	formatted := kustomize.New().
		KrmFunction(m.Repo, "khres.dev/"+project, workspace.ProjectDir(project)).
		Exec(kustomize.New().Ctr(), owned)
	return m.Source.WithChanges(formatted).Changes(m.Source).Sync(ctx)
}
