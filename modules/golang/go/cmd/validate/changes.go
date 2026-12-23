// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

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

// fmtChanges is the DAG link, as Dagger names it, of the function that returns
// go fmt's changes, what the Changes check examines.
const fmtChanges = "dag://#GolangCommand.changes"

// Changes fails when go fmt's changes hold more or less than it wrote.
//
// The golang module returns what go fmt changed in the source as a Changeset,
// which a caller applies over a working tree. Its container leaves the
// source's .git directory out, so the Changeset must hold the file go fmt
// rewrote and must not remove .git, which is still there once the changes
// are applied.
//
// Its receipt examines the function that returns the changes, by its DAG
// link, and finds there each way they differ from what go fmt wrote.
//
// +check
func (*GoValidate) Changes(ctx context.Context) error {
	return keep(ctx, "go-validate changes", func(run *sarif.Run) error {
		return changes(ctx, run)
	})
}

// changes runs go fmt over a planted module, and fills run with the function
// that returns its changes and what is wrong with them.
func changes(ctx context.Context, run *sarif.Run) error {
	source := core.NewDirectory().
		WithNewFile("go.mod", "module example.com/planted\n\ngo 1.24\n").
		WithNewFile(unformattedGo, "package main\nfunc main(){}\n").
		WithNewFile(gitFile, "ref: refs/heads/main\n")

	set := gotool.New(gotool.GolangOpts{Source: source}).Fmt().Changes()

	modified, err := set.ModifiedPaths(ctx)
	if err != nil {
		return err
	}

	added, err := set.AddedPaths(ctx)
	if err != nil {
		return err
	}

	removed, err := set.RemovedPaths(ctx)
	if err != nil {
		return err
	}

	kept, err := source.WithChanges(set).Exists(ctx, gitFile)
	if err != nil {
		return err
	}

	outcome.Reported(run, outcome.KindDaggerFunction, fmtChanges)
	judge(run, "changes-differ", changesFindings(added, modified, removed, kept))

	return nil
}

// changesFindings returns a finding when go fmt's changes, the paths they
// add, modify and remove, are not the one file it rewrote, and one when, once
// applied, they left the source's .git directory out: kept is whether it is
// still there.
func changesFindings(added, modified, removed []string, kept bool) []finding {
	var found []finding

	if !slices.Equal(modified, []string{unformattedGo}) || len(added) > 0 || len(removed) > 0 {
		found = append(found, finding{file: fmtChanges, message: fmt.Sprintf(
			"go fmt added %q, modified %q and removed %q; want only %s modified",
			added, modified, removed, unformattedGo)})
	}

	if !kept {
		found = append(found, finding{
			file: fmtChanges, message: "go fmt's changes, applied, removed " + gitFile,
		})
	}

	return found
}
