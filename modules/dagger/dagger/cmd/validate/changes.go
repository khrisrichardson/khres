// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"dagger.io/dagger/core"

	"dagger/dagger-validate/internal/dagger"
	gotool "dagger/dagger-validate/internal/dagger/clients/golang"
	"dagger/dagger-validate/internal/dagger/clients/shfmt"
)

// Planted files the Changes check runs its tools over.
const (
	// unformattedScript is a script shfmt rewrites.
	unformattedScript = "unformatted.sh"
	// formattedScript is a script shfmt leaves as it is: listing it, shfmt
	// exits zero, since it lists only a file it would rewrite.
	formattedScript = "formatted.sh"
	// unformattedGo is a Go file go fmt rewrites.
	unformattedGo = "main.go"
	// gitFile is a file of the .git directory the Go toolchain's container
	// leaves out of its source.
	gitFile = ".git/HEAD"
)

// changed is what a Changeset adds, modifies and removes, by path.
type changed struct {
	Added, Modified, Removed []string
}

// Changes fails when a tool module's changes hold more or less than its tool wrote.
//
// A tool module returns what its tool changed in the source as a Changeset,
// which a caller applies over a working tree, so the Changeset must hold the
// files the tool wrote and no other. It runs tools over planted sources: shfmt,
// from the generated flag template, listing a file it would not rewrite,
// which writes nothing, and rewriting a file, which writes it alone; and go fmt,
// from the golang module, whose container leaves the source's .git directory
// out, which must still be there once the changes are applied.
//
// +check
func (*DaggerValidate) Changes(ctx context.Context) error {
	scripts := core.NewDirectory().
		WithNewFile(unformattedScript, "if true;then\necho a\nfi\n").
		WithNewFile(formattedScript, "echo b\n")
	module := core.NewDirectory().
		WithNewFile("go.mod", "module example.com/planted\n\ngo 1.24\n").
		WithNewFile(unformattedGo, "package main\nfunc main(){}\n").
		WithNewFile(gitFile, "ref: refs/heads/main\n")

	cases := []struct {
		name    string
		changes *dagger.Changeset
		want    changed
	}{
		{
			name: "shfmt -l",
			changes: shfmt.New(shfmt.ShfmtOpts{
				Source: scripts, Args: []string{"-l", formattedScript},
			}).Changes(),
		},
		{
			name: "shfmt -w",
			changes: shfmt.New(shfmt.ShfmtOpts{
				Source: scripts, Args: []string{"-w", unformattedScript},
			}).Changes(),
			want: changed{Modified: []string{unformattedScript}},
		},
		{
			name:    "go fmt",
			changes: gotool.New(gotool.GolangOpts{Source: module}).Fmt().Changes(),
			want:    changed{Modified: []string{unformattedGo}},
		},
	}

	wrong := make([]string, len(cases))

	// The group's context ends when Wait returns, so it is not the one the
	// check goes on with.
	g, gctx := errgroup.WithContext(ctx)
	for i, c := range cases {
		g.Go(func() error {
			got, err := changesOf(gctx, c.changes)
			if err != nil {
				return fmt.Errorf("%s: %w", c.name, err)
			}

			if !got.equal(c.want) {
				wrong[i] = fmt.Sprintf("%s changed %+v; want %+v", c.name, got, c.want)
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	if kept, err := module.WithChanges(cases[2].changes).Exists(ctx, gitFile); err != nil {
		return err
	} else if !kept {
		return fmt.Errorf("go fmt's changes, applied, removed %s", gitFile)
	}

	if found := slices.DeleteFunc(wrong, func(s string) bool { return s == "" }); len(found) > 0 {
		return fmt.Errorf("these tool modules' changes are not what their tool wrote:\n%s",
			strings.Join(found, "\n"))
	}

	return nil
}

// changesOf returns the paths changes adds, modifies and removes.
func changesOf(ctx context.Context, changes *dagger.Changeset) (changed, error) {
	var (
		c   changed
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
func (c changed) equal(o changed) bool {
	return slices.Equal(c.Added, o.Added) && slices.Equal(c.Modified, o.Modified) &&
		slices.Equal(c.Removed, o.Removed)
}
