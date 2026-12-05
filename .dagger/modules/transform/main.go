// Package main is a Dagger module of the workspace's own generators: pins,
// format, update, CRDs and the README's reference tables. Dagger runs
// generators in parallel against the same workspace, so a generator per pin
// transformer could not build on another's output; Pins runs the pin
// transformers in order, each on the previous one's result, and returns a
// single changeset.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/transform/internal/dagger"
	"dagger/transform/internal/dagger/clients/kustomize"
)

// Transform generates the workspace's pins, formatting, Go module updates, CRDs
// and README reference tables.
type Transform struct {
	// +private
	SSHPrivateKey *dagger.Secret

	// +private
	DockerConfig *dagger.File

	// +private
	NpmToken *dagger.Secret

	// +private
	GitHubToken *dagger.Secret
}

// New takes the credentials the transformers may need.
func New(
	// SSH private key for private git remotes.
	// +optional
	sshPrivateKey *dagger.Secret,
	// Docker config file for private registries.
	// +optional
	dockerConfig *dagger.File,
	// npm token for private packages.
	// +optional
	npmToken *dagger.Secret,
	// GitHub token for GitHub's API, which limits unauthenticated reads to 60 an
	// hour; pins needs it when a setter names a release asset.
	// +optional
	githubToken *dagger.Secret,
) *Transform {
	return &Transform{
		SSHPrivateKey: sshPrivateKey,
		DockerConfig:  dockerConfig,
		NpmToken:      npmToken,
		GitHubToken:   githubToken,
	}
}

// Pins brings every pinned version in the workspace up to date.
//
// It runs every pin transformer the workspace has, as the kustomize module finds
// them, each on the output of the one before and after those its module depends
// on, so Git tags come first. A transformer with no setter to update changes
// nothing.
// +generate
// +cache="session"
func (m *Transform) Pins(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) {
	source := workspace.Sources(ws)
	functions, err := kustomize.New().Functions(ctx, ws)
	if err != nil {
		return nil, fmt.Errorf("find the pin transformers: %w", err)
	}
	src := source
	for _, f := range functions {
		name, err := f.Name(ctx)
		if err != nil {
			return nil, err
		}
		changes := f.Changes(src, kustomize.KustomizeKrmFunctionChangesOpts{
			SSHPrivateKey: m.SSHPrivateKey,
			DockerConfig:  m.DockerConfig,
			NpmToken:      m.NpmToken,
			GitHubToken:   m.GitHubToken,
		})
		if src, err = apply(ctx, src, changes); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return src.Changes(source), nil
}

// Format runs every formatter: Go, TOML, shell, YAML and Markdown.
//
// gofumpt, the stricter gofmt kres enforces, then golangci-lint's formatters,
// gofmt's rewrite rules and goimports, on Go; taplo on TOML; shfmt on shell
// scripts; and on Markdown, shfmt on its shell blocks, kyaml on its YAML blocks
// and on every YAML file, then Prettier. Each formats files no other touches,
// so they run at once. Its stale check fails when a committed file is
// unformatted.
// +generate
func (*Transform) Format(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) {
	return inParallel(ctx, workspace.Sources(ws), formatters, inTurn)
}

// formatters are Format's steps, in groups that format different files. A
// group's steps run in turn, each on what the last wrote.
var formatters = [][]formatStep{
	{{"gofumpt", gofumptFormat}, {"golangci-lint fmt", golangciFormat}},
	{{"taplo", taploFormat}},
	{{"shfmt", shfmtFormat}},
	{{"shfmt on Markdown", shellBlocksFormat}, {"kyaml", yamlFormat}, {"prettier", prettierFormat}},
}

// formatStep is a formatter, named for its errors.
type formatStep struct {
	name string
	run  func(context.Context, *dagger.Directory) (*dagger.Changeset, error)
}

// inTurn runs steps one after another on source, and returns what they changed.
func inTurn(
	ctx context.Context, source *dagger.Directory, steps []formatStep,
) (*dagger.Changeset, error) {
	formatted := source
	for _, step := range steps {
		changes, err := step.run(ctx, formatted)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", step.name, err)
		}
		if formatted, err = apply(ctx, formatted, changes); err != nil {
			return nil, fmt.Errorf("%s: %w", step.name, err)
		}
	}
	return formatted.Changes(source), nil
}

// inParallel runs fn on source for every item at once, and returns their
// changes together, or every failure. The items must change different files.
func inParallel[T any](
	ctx context.Context, source *dagger.Directory, items []T,
	fn func(context.Context, *dagger.Directory, T) (*dagger.Changeset, error),
) (*dagger.Changeset, error) {
	changes := make([]*dagger.Changeset, len(items))
	errs := make([]error, len(items))
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Go(func() { changes[i], errs[i] = fn(ctx, source, item) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return source.Changes(source).WithChangesets(changes).Sync(ctx)
}

// Update moves every Go module and dagger.lock to their newest dependencies.
//
// It runs go fix first, then upgrades any dependency that still carries a known
// vulnerability the code reaches to the version that fixes it. dagger.lock holds
// what Dagger resolves for itself, such as the Go SDK's version, so it moves in
// the same reviewed change as the modules.
// +generate
// +cache="session"
func (*Transform) Update(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) {
	source := workspace.Sources(ws)
	changes, err := goUpdate(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("go update: %w", err)
	}
	updated, err := apply(ctx, source, changes)
	if err != nil {
		return nil, fmt.Errorf("go update: %w", err)
	}
	fixes, err := vulnFix(ctx, updated)
	if err != nil {
		return nil, fmt.Errorf("vulnerability fixes: %w", err)
	}
	fixed, err := apply(ctx, updated, fixes)
	if err != nil {
		return nil, fmt.Errorf("vulnerability fixes: %w", err)
	}
	lock := ws.WithUpdatedLock(core.WorkspaceWithUpdatedLockOpts{NoGenerate: true}).File(lockFile)
	return fixed.WithFile(lockFile, lock).Changes(source), nil
}

// lockFile is the file Dagger records its own resolutions in.
const lockFile = "dagger.lock"

// Crds regenerates every CustomResourceDefinition from its Go types.
//
// It runs the pinned controller-gen. Its stale check fails when a committed CRD
// no longer matches the types it is generated from.
// +generate
func (*Transform) Crds(ctx context.Context, ws *dagger.Workspace) (*dagger.Changeset, error) {
	changes, err := crds(ctx, workspace.Sources(ws))
	if err != nil {
		return nil, err
	}
	return changes.Sync(ctx)
}

// apply returns dir with changes applied, evaluating them so a failure is
// reported by the step that caused it.
func apply(
	ctx context.Context, dir *dagger.Directory, changes *dagger.Changeset,
) (*dagger.Directory, error) {
	if _, err := changes.Sync(ctx); err != nil {
		return nil, err
	}
	return dir.WithChanges(changes), nil
}
