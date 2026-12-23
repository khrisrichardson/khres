// Package main is a Dagger module of the workspace's own generators: pins,
// format, go fix, update, workspace replaces, CRDs and the README's reference
// tables.
// Dagger runs generators in parallel against the same workspace, so a
// generator per pin transformer could not build on another's output; Pins runs
// the pin transformers in order, each on the previous one's result, and
// returns a single diff.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/transform/internal/dagger"
	gotool "dagger/transform/internal/dagger/clients/golang"
	"dagger/transform/internal/dagger/clients/kustomize"
)

// Transform generates the workspace's pins, formatting, go fix's rewrites, Go
// module updates and workspace replaces, CRDs and README reference tables.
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

// pinsFiles is what Pins reads, every file a setter may be in and the pin
// transformers it runs, and what it writes: the values of the setters that name
// a source. It follows the network, so no change wakes it.
var pinsFiles = declaration.Files{
	Inputs:  declaration.AllFiles,
	Network: true,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{"**/*.yaml", "**/*.yml"},
		Part: khrespins.SourceSetters(),
	}},
}

// Pins brings every pinned version in the workspace up to date.
//
// It runs every pin transformer the workspace has: each KRM function the
// kustomize module finds that pins a setter of the workspace, as its Claims
// say. Each runs on the output of the one before, and after those its module
// depends on, so Git tags come first. A transformer with no setter to update
// changes nothing. A pin moved to an image or GitHub release asset that its signature
// rule rejects, such as a release published unsigned, stays where it was; the
// next run tries again. A pin moves only to a release published at least
// releaseAge before the day it runs: see releasedBefore. For each source whose
// pins moved or held, Pins prints a line on standard error saying why, which
// UpgradeNotes reads.
// +generate
// +cache="session"
func (t *Transform) Pins(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, pinsFiles, &cs, &err)

	source := pinsFiles.Source(ws)

	functions, err := kustomize.New().Functions(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("find the KRM functions: %w", err)
	}

	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	fns := make([]*kustomize.KustomizeKrmFunction, len(functions))
	for i := range functions {
		fns[i] = &functions[i]
	}

	transformers, err := pinSet(ctx, fns, claimable(pins))
	if err != nil {
		return nil, err
	}

	src := source

	var results []engineResult

	for _, f := range transformers {
		name, err := f.Name(ctx)
		if err != nil {
			return nil, err
		}

		outcome := f.Outcome(src, kustomize.KustomizeKrmFunctionOutcomeOpts{
			SSHPrivateKey:  t.SSHPrivateKey,
			DockerConfig:   t.DockerConfig,
			NpmToken:       t.NpmToken,
			GitHubToken:    t.GitHubToken,
			ReleasedBefore: releasedBefore(time.Now()),
		})
		if src, err = apply(ctx, src, outcome.Changes()); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		reported, err := engineResults(ctx, outcome)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		results = append(results, reported...)
	}

	return holdRejected(ctx, source, src, results)
}

// engineResults returns what outcome's results say of the pins they moved or
// held: each result's source, reason and detail, those with a reason alone.
func engineResults(
	ctx context.Context, outcome *kustomize.KustomizeOutcome,
) ([]engineResult, error) {
	reported, err := outcome.Results(ctx)
	if err != nil {
		return nil, err
	}

	var out []engineResult

	for i := range reported {
		var r engineResult
		if r.Reason, err = reported[i].Reason(ctx); err != nil {
			return nil, err
		}

		if r.Reason == "" {
			continue
		}

		if r.Source, err = reported[i].Source(ctx); err != nil {
			return nil, err
		}

		if r.Detail, err = reported[i].Detail(ctx); err != nil {
			return nil, err
		}

		out = append(out, r)
	}

	return out, nil
}

// releaseAge is the release-age floor: how long a release must have been
// published before a pin moves to it. A compromised release is usually found
// and pulled within days, so the floor keeps one out of the weekly upgrade.
const releaseAge = 3 * day

// day is how long a day is, which the release-age floor's cutoff is rounded to.
const day = 24 * time.Hour

// releasedBefore returns the release-age floor's cutoff for a run at now, as
// RFC 3339: releaseAge before the start of now's day, in UTC, so every run of
// one day passes the pin transformers the same cutoff.
func releasedBefore(now time.Time) string {
	return now.UTC().Truncate(day).Add(-releaseAge).Format(time.RFC3339)
}

// holdRejected returns what the pin transformers changed of source, pinned,
// with each pin whose new release its signature rule rejects held, as holdPins
// holds it, and prints on standard error a pinRecord for each source whose pins
// moved or held, as results and holdPins say why.
func holdRejected(
	ctx context.Context, source, pinned *dagger.Directory, results []engineResult,
) (*dagger.Changeset, error) {
	out, held, was, now, err := holdPins(ctx, source, pinned)
	if err != nil {
		return nil, err
	}

	for _, r := range pinRecords(results, held, was, now) {
		line, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}

		fmt.Fprintln(os.Stderr, recordPrefix+string(line))
	}

	return out.Changes(source), nil
}

// UpgradeNotes returns, in Markdown, why each pin moved or held, from the log
// of one or more reconciles that ran Pins: a table for each reason, the moves
// past the release-age floor and the pins that held first. It returns nothing
// when the log holds no pin's record.
func (*Transform) UpgradeNotes(
	ctx context.Context,
	// The reconciles' log, as their standard error printed it.
	log *dagger.File,
) (string, error) {
	// A run's log can outgrow what File.contents reads, so only the lines
	// that can hold a record are read, which grep picks out; grep's exit 1
	// means none.
	contents, err := gotool.New().Ctr().
		WithMountedFile("/reconcile.log", log).
		WithExec([]string{
			shell, "-c", `grep -F "$1" /reconcile.log || [ $? -eq 1 ]`,
			shell, "] | " + recordPrefix + "{",
		}).
		Stdout(ctx)
	if err != nil {
		return "", err
	}

	records, err := parseRecords(contents)
	if err != nil {
		return "", err
	}

	return renderRecords(records), nil
}

// Format runs every formatter: Go, TOML, shell, YAML and Markdown.
//
// gofumpt, the stricter gofmt kres enforces, then golangci-lint's formatters,
// gofmt's rewrite rules and goimports, on Go; taplo on TOML; shfmt on shell
// scripts; and on Markdown, shfmt on its shell blocks, kyaml on its YAML blocks
// and on every YAML file, then Prettier. Each formats files no other touches,
// so they run at once. One that finds none of its files fails, since its search
// is then broken. Its stale check fails when a committed file is unformatted.
// +generate
func (*Transform) Format(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, formatFiles, &cs, &err)

	return inParallel(ctx, formatFiles.Source(ws), formatters, inTurn)
}

// formatFiles is what Format reads and writes: the layout of every file a
// formatter reads, which is any file, as shfmt finds a script by its first
// line. A layout yields to every other claim: a file a generator writes whole,
// and what a generator owns of a file, stay as that generator wrote them.
var formatFiles = declaration.Files{
	Inputs: declaration.AllFiles,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: declaration.AllFiles, Part: declaration.Layout(),
	}},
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
// A Go module's direct requirements move only to versions published by the
// release-age floor's cutoff, as pins do: see releasedBefore. Its go directive
// is the one `decision://a-library-names-the-oldest-go-its-dependencies-allow`
// calls for.
//
// dagger.lock holds what Dagger resolves for itself, such as the Go SDK's
// version, so it moves in the same reviewed change as the modules. Floors,
// which runs in every reconcile, then moves any requirement a known
// vulnerability still affects.
// +generate
// +cache="session"
func (*Transform) Update(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, updateFiles, &cs, &err)

	source := updateFiles.Source(ws)

	changes, err := goUpdate(ctx, source)
	if err != nil {
		return nil, fmt.Errorf("go update: %w", err)
	}

	updated, err := apply(ctx, source, changes)
	if err != nil {
		return nil, fmt.Errorf("go update: %w", err)
	}

	lock := updateFiles.WithUpdatedLock(ws, core.WorkspaceWithUpdatedLockOpts{NoGenerate: true}).
		File(lockFile)

	return updated.WithFile(lockFile, lock).Changes(source), nil
}

// lockFile is the file Dagger records its own resolutions in.
const lockFile = "dagger.lock"

// shell is the shell a script runs in, by name, and the name it runs under.
const shell = "sh"

// updateFiles is what Update reads, every Go module and what Dagger resolves for
// itself, and what it writes: the lock file, each module's direct
// requirements, and what go mod tidy derives from them. It follows the network,
// so no change wakes it.
var updateFiles = declaration.Files{
	Inputs:        declaration.AllFiles,
	DaggerModules: true,
	Network:       true,
	Outputs: []declaration.Output{
		{Kind: declaration.Exclusive, Paths: []string{lockFile}},
		{Kind: declaration.Shared, Paths: []string{module.GoMods}, Part: module.GoRequires()},
		{Kind: declaration.Shared, Paths: module.GoModFiles, Part: module.Tidy()},
	},
}

// crdsFiles is what Crds reads, the Go modules whose types controller-gen reads
// and .gitattributes, which says which Go files are generated, and the CRDs it
// writes.
var crdsFiles = declaration.Files{
	Inputs: []string{
		module.GoSources, module.GoMods, module.GoSums, declaration.Attributes,
	},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{"**/api/*/*_transformers.yaml"},
	}},
}

// Crds regenerates every CustomResourceDefinition from its Go types.
//
// It runs the pinned controller-gen. Its stale check fails when a committed CRD
// no longer matches the types it is generated from.
// +generate
func (*Transform) Crds(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, crdsFiles, &cs, &err)

	changes, err := crds(ctx, crdsFiles.Source(ws))
	if err != nil {
		return nil, err
	}

	return changes.Sync(ctx)
}

// tidyFiles is what Tidy reads, the Go packages and the dagger.toml that names
// the Dagger modules it leaves out, and writes: what go mod tidy derives in
// each module. The module proxy serves a version as it was first published, so
// only a change here changes what it writes.
var tidyFiles = declaration.Files{
	Inputs: slices.Concat(module.PackageFiles, []string{declaration.Config}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: module.GoModFiles, Part: module.Tidy(),
	}},
}

// Tidy runs go mod tidy in every Go module that is not a Dagger module.
//
// go-sdk/generate tidies the Dagger modules. Each module then requires what its
// packages import, and what the modules it replaces import, with their
// checksums.
//
// Its stale check fails when a go.mod or go.sum is not what tidying writes.
// +generate
func (*Transform) Tidy(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, tidyFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, tidyFiles)
	if err != nil {
		return nil, err
	}

	mods, err := module.GoModules(ctx, src)
	if err != nil {
		return nil, err
	}

	daggerModules, err := daggertoml.ModuleDirs(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	mods = slices.DeleteFunc(mods, func(m module.GoModule) bool {
		return slices.Contains(daggerModules, m.Path)
	})

	return module.EachChange(ctx, src, mods,
		func(_ context.Context, m module.GoModule) (*dagger.Changeset, error) {
			return gotool.New(gotool.GolangOpts{Source: src}).WithWorkDir(m.Path).
				Mod().Tidy().Changes(), nil
		})
}

// fixFiles is what Fix reads, the Go packages, and writes: what go fix
// rewrites, which it claims as a formatter claims a layout. go fix rewrites
// from the code and the go directive alone, so only a change here changes
// what it writes.
var fixFiles = declaration.Files{
	Inputs: module.PackageFiles,
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: []string{module.GoSources}, Part: declaration.Layout(),
	}},
}

// Fix runs go fix in every Go module.
//
// go fix rewrites code to the idioms the module's go directive allows, such as
// maps.Copy for a loop that copies a map, keeping what the code does.
//
// Its stale check fails when go fix would still rewrite a Go file.
// +generate
func (*Transform) Fix(ctx context.Context, ws *dagger.Workspace) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, fixFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, fixFiles)
	if err != nil {
		return nil, err
	}

	mods, err := module.GoModules(ctx, src)
	if err != nil {
		return nil, err
	}

	return module.EachChange(ctx, src, mods,
		func(_ context.Context, m module.GoModule) (*dagger.Changeset, error) {
			return gotool.New(gotool.GolangOpts{Source: src}).WithWorkDir(m.Path).
				Fix().WithExec([]string{"./..."}).Changes(), nil
		})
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
