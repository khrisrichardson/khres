// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package workspace runs a reconcile on a Dagger workspace: it implements the
// planner's State over the workspace, its generators and their changesets, and
// plans the checks a change reaches, what it reaches of a reconcile, and what
// the changes of the Git history woke.
package workspace

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// Reconcile returns the change that brings what the generators of ws write up
// to date with start, a change to it: what the generators start reaches make,
// in turn, until none changes anything. With opts.All, start is ignored and
// every generator runs. Each generator's change is held to its declaration.
func Reconcile(
	ctx context.Context, ws *core.Workspace, start *core.Changeset, opts reconcile.Options,
) (*core.Changeset, error) {
	view := unchanged(ws)

	s := &live{ws: view, log: opts.Log}
	if err := reconcile.Settle[*core.Changeset](ctx, s, start, opts); err != nil {
		return nil, err
	}

	return s.ws.Changes(core.WorkspaceChangesOpts{From: view}), nil
}

// unchanged returns ws with an empty change applied. The engine digests a
// directory read from the checkout itself otherwise than the same files read
// from a workspace with changes, so a reconcile that read the checkout before
// its first change and the changed workspace after would give a generator the
// same files under two digests, and the generator's cached result from the
// one would not serve the other. Read through this view, unchanged files keep
// one digest from the first run to the last, and from one reconcile to the
// next.
func unchanged(ws *core.Workspace) *core.Workspace {
	return ws.WithChanges(core.NewChangeset())
}

// live is the workspace a reconcile changes, through Dagger.
type live struct {
	ws  *core.Workspace
	log io.Writer
	// entrypoints are the patterns of the modules' entrypoints, as the
	// generators were last found.
	entrypoints []string
}

func (l *live) source() *core.Directory {
	return declaration.Sources(l.ws)
}

func (l *live) Generators(ctx context.Context) (map[string]reconcile.Generator, error) {
	source := l.source()

	gens, err := directory.Generators(ctx, source, l.ws.Artifacts())
	if err != nil {
		return nil, err
	}

	if l.entrypoints, err = directory.Entrypoints(ctx, source); err != nil {
		return nil, err
	}

	var reads []string
	for _, f := range gens {
		reads = append(reads, f.Inputs...)
	}

	found, err := discovery.Discover(ctx, treedirectory.Tree{Directory: source}, reads)
	if err != nil {
		return nil, err
	}

	names := slices.Sorted(maps.Keys(gens))

	code, err := directory.Code(ctx, source, names)
	if err != nil {
		return nil, err
	}

	clients, err := directory.ClientCode(ctx, source, names)
	if err != nil {
		return nil, err
	}

	out := make(map[string]reconcile.Generator, len(gens))
	for _, name := range names {
		out[name] = reconcile.Generator{
			Files: discovery.WithDiscovered(gens[name], found),
			Code:  code[name], ClientCode: clients[name],
		}
	}

	return out, nil
}

func (l *live) Matching(ctx context.Context, patterns []string) ([]string, error) {
	return treedirectory.Tree{Directory: l.source()}.Matching(ctx, patterns)
}

func (l *live) Written(
	ctx context.Context, f model.Files, among func(string) bool,
) ([]ownership.Write, error) {
	return ownership.Written(ctx, f, treedirectory.Tree{Directory: l.source()}, among)
}

func (l *live) Run(
	ctx context.Context, name string, gens ownership.Declarations,
) (*core.Changeset, error) {
	found, err := l.ws.Artifacts().FilterPath(strings.Split(name, "/")).AsGenerators(ctx)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", name, err)
	}

	if len(found) != 1 {
		return nil, fmt.Errorf("found %d generators named %s", len(found), name)
	}

	began := time.Now()

	c, err := found[0].Changeset().Sync(ctx)
	if err != nil {
		return nil, reconcile.GeneratorError{Err: err}
	}

	ran := time.Since(began)
	began = time.Now()

	if err := gens.Check(ctx, name, treedirectory.Changes{Changeset: c}); err != nil {
		return nil, err
	}

	reconcile.Logf(l.log, "  %s ran in %s; its ownership check took %s\n",
		name, ran.Round(reconcile.Precision), time.Since(began).Round(reconcile.Precision))

	return c, nil
}

func (l *live) Apply(c *core.Changeset) {
	l.ws = l.ws.WithChanges(c)
}

func (*live) Reaches(ctx context.Context, c *core.Changeset, patterns []string) (bool, error) {
	empty, err := c.Filter(core.ChangesetFilterOpts{Include: patterns}).IsEmpty(ctx)
	if err != nil {
		return false, fmt.Errorf("compare changes: %w", err)
	}

	return !empty, nil
}

func (l *live) Digest(ctx context.Context) (string, error) {
	return l.source().Digest(ctx)
}

func (*live) Changed(ctx context.Context, c *core.Changeset) ([]string, error) {
	var out []string

	for _, paths := range []func(context.Context) ([]string, error){
		c.AddedPaths, c.ModifiedPaths, c.RemovedPaths,
	} {
		p, err := paths(ctx)
		if err != nil {
			return nil, fmt.Errorf("list changes: %w", err)
		}

		out = append(out, p...)
	}

	return out, nil
}

func (l *live) Declares(ctx context.Context, c *core.Changeset) (bool, error) {
	config, err := l.Reaches(ctx, c, slices.Concat(model.ModuleConfig, l.entrypoints))
	if err != nil || config {
		return config, err
	}

	changed, err := treedirectory.Changes{Changeset: c}.
		Changed(ctx, []string{model.DeclarationSources}, nil)
	if err != nil || len(changed) == 0 {
		return false, err
	}

	rules, err := attributes.Read(ctx, treedirectory.Tree{Directory: l.source()})
	if err != nil {
		return false, err
	}

	return slices.ContainsFunc(changed, func(name string) bool {
		return !strings.HasSuffix(name, "/") && !rules.Generated(name)
	}), nil
}
