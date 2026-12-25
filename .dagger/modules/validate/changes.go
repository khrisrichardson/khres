// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/shfmt"
)

// Planted files the Changes check runs its tools over.
const (
	// unformattedScript is a script shfmt rewrites.
	unformattedScript = "unformatted.sh"
	// formattedScript is a script shfmt leaves as it is: listing it, shfmt
	// exits zero, since it lists only a file it would rewrite.
	formattedScript = "formatted.sh"
)

// changedPaths is what a Changeset adds, modifies and removes, by path.
type changedPaths struct {
	Added, Modified, Removed []string
}

// Changes fails when a tool module's changes hold more or less than its tool wrote.
//
// A tool module returns what its tool changed in the source as a Changeset,
// which a caller applies over a working tree, so the Changeset must hold the
// files the tool wrote and no other. It runs shfmt, from the generated flag
// template, over planted sources: listing a file it would not rewrite, which
// writes nothing, and rewriting a file, which writes it alone.
//
// Its receipt examines the function each case calls, by its DAG link, and
// finds each case whose changes differ from what shfmt wrote, at that
// function.
//
// +check
func (*Validate) Changes(ctx context.Context) error {
	return keep(ctx, "validate changes", func(run *sarif.Run) error {
		scripts := core.NewDirectory().
			WithNewFile(unformattedScript, "if true;then\necho a\nfi\n").
			WithNewFile(formattedScript, "echo b\n")

		cases := []struct {
			args []string
			want changedPaths
		}{
			{args: []string{"-l", formattedScript}},
			{
				args: []string{"-w", unformattedScript},
				want: changedPaths{Modified: []string{unformattedScript}},
			},
		}

		wrong := make([][]checks.Finding, len(cases))

		// The group's context ends when Wait returns, so it is not the one the
		// check goes on with.
		g, gctx := errgroup.WithContext(ctx)
		for i, c := range cases {
			g.Go(func() error {
				changes := shfmt.New(shfmt.ShfmtOpts{Source: scripts, Args: c.args}).Changes()

				got, err := changesOf(gctx, changes)
				if err != nil {
					return fmt.Errorf("shfmt %s: %w", strings.Join(c.args, " "), err)
				}

				wrong[i] = changesFindings(c.args, got, c.want)

				return nil
			})
		}

		if err := g.Wait(); err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindDaggerFunction, link("Shfmt", "changes"))
		judge(run, slices.Concat(wrong...))

		return nil
	})
}

// changesFindings returns a finding when got, what shfmt run with args
// changed, is not want.
func changesFindings(args []string, got, want changedPaths) []checks.Finding {
	if got.equal(want) {
		return nil
	}

	return []checks.Finding{{
		URI: link("Shfmt", "changes"), Rule: "changes-differ",
		Message: fmt.Sprintf("shfmt %s changed %+v; want %+v", strings.Join(args, " "), got, want),
	}}
}

// changesOf returns the paths changes adds, modifies and removes.
func changesOf(ctx context.Context, changes *dagger.Changeset) (changedPaths, error) {
	var (
		c   changedPaths
		err error
	)

	if c.Added, err = changes.AddedPaths(ctx); err != nil {
		return c, err
	}

	if c.Modified, err = changes.ModifiedPaths(ctx); err != nil {
		return c, err
	}

	c.Removed, err = changes.RemovedPaths(ctx)

	return c, err
}

// equal reports whether c and o change the same paths, an empty list and none
// alike.
func (c changedPaths) equal(o changedPaths) bool {
	return slices.Equal(c.Added, o.Added) && slices.Equal(c.Modified, o.Modified) &&
		slices.Equal(c.Removed, o.Removed)
}
