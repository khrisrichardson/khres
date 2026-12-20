// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"

	"dagger.io/dagger/core"

	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// Planted files the Changes check runs go fmt over.
const (
	// unformattedGo is a Go file go fmt rewrites.
	unformattedGo = "main.go"
	// gitFile is a file of the .git directory the Go toolchain's container
	// leaves out of its source.
	gitFile = ".git/HEAD"
)

// Changes fails when go fmt's changes hold more or less than it wrote.
//
// The golang module returns what go fmt changed in the source as a Changeset,
// which a caller applies over a working tree. Its container leaves the
// source's .git directory out, so the Changeset must hold the file go fmt
// rewrote and must not remove .git, which is still there once the changes
// are applied.
//
// +check
func (*GoValidate) Changes(ctx context.Context) error {
	module := core.NewDirectory().
		WithNewFile("go.mod", "module example.com/planted\n\ngo 1.24\n").
		WithNewFile(unformattedGo, "package main\nfunc main(){}\n").
		WithNewFile(gitFile, "ref: refs/heads/main\n")

	changes := gotool.New(gotool.GolangOpts{Source: module}).Fmt().Changes()

	modified, err := changes.ModifiedPaths(ctx)
	if err != nil {
		return err
	}

	added, err := changes.AddedPaths(ctx)
	if err != nil {
		return err
	}

	removed, err := changes.RemovedPaths(ctx)
	if err != nil {
		return err
	}

	if !slices.Equal(modified, []string{unformattedGo}) || len(added) > 0 || len(removed) > 0 {
		return fmt.Errorf("go fmt added %q, modified %q and removed %q; want only %s modified",
			added, modified, removed, unformattedGo)
	}

	kept, err := module.WithChanges(changes).Exists(ctx, gitFile)
	if err != nil {
		return err
	}

	if !kept {
		return fmt.Errorf("go fmt's changes, applied, removed %s", gitFile)
	}

	return nil
}
