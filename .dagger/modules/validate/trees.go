// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"testing/fstest"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/treetest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/validate/internal/dagger/clients/shfmt"
)

const (
	// treesPackage adapts Dagger's trees to the engine's ports.
	treesPackage = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/" +
		"engine/tree/directory"
	// ruleTreesDiffer is the rule of each of Trees' findings.
	ruleTreesDiffer = "trees-differ"
	// executable is the bits of a file's mode any of which lets it be run.
	executable = 0o111
)

// Trees fails when Dagger's trees and edits differ from the engine's contract.
//
// The engine and the generators read a tree, and change one, through ports
// that Dagger's Directory and a tree on the host both implement. Go tests hold
// the host's to treetest's cases, which need no engine. This check holds
// Dagger's to the same ones: what a planted tree and a change to it read as,
// and what each edit changes or is refused for. It also holds a Dagger directory
// read as an fs.FS to Go's own test of one, and to a file that is no text.
//
// Its receipt examines the package that adapts Dagger's trees, and finds each
// case where it differs.
//
// +check
func (*Validate) Trees(ctx context.Context) error {
	return keep(ctx, "validate trees", func(run *sarif.Run) error {
		before, after := treetest.Trees()
		wrong := treetest.Judge(ctx, directory.Changes{
			Changeset: filesOf(after).Changes(filesOf(before)),
		})

		edits, err := wrongEdits(ctx)
		if err != nil {
			return err
		}

		files, err := wrongFiles(ctx)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindGoPackage, treesPackage)
		judge(run, treesFindings(slices.Concat(wrong, edits, files)))

		return nil
	})
}

// treesFindings returns a finding for each of wrong, what differs.
func treesFindings(wrong []string) []checks.Finding {
	found := make([]checks.Finding, 0, len(wrong))
	for _, message := range wrong {
		found = append(found, checks.Finding{
			URI: treesPackage, Rule: ruleTreesDiffer, Message: message,
		})
	}

	return found
}

// wrongEdits returns what is wrong with what Dagger makes of each of
// treetest's edits, after the name of its case.
func wrongEdits(ctx context.Context) ([]string, error) {
	from, err := directory.Of(treetest.EditsFrom())
	if err != nil {
		return nil, err
	}

	cases := treetest.EditCases()
	wrong := make([][]string, len(cases))

	// No case fails the group: an error is an edit refused, for Judge.
	var g errgroup.Group
	for i := range cases {
		g.Go(func() error {
			c := &cases[i]

			cs, err := directory.Edit(ctx, from, c.Edits)
			for _, w := range c.Judge(ctx, edited(cs), err) {
				wrong[i] = append(wrong[i], c.Name+": "+w)
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return slices.Concat(wrong...), nil
}

// wrongFiles returns how a Dagger directory, read as an fs.FS, differs from what
// Go asks of one, and whether it changes a file that is no text.
func wrongFiles(ctx context.Context) (wrong []string, err error) {
	const plain, script, link, binary = "plain.txt", "dir/script.sh", "link", "dir/binary"

	d, err := directory.Of(fstest.MapFS{
		plain:  {Data: []byte("plain\n"), Mode: 0o644},
		script: {Data: []byte("script\n"), Mode: 0o755},
		link:   {Data: []byte(plain), Mode: fs.ModeSymlink | 0o777},
	})
	if err != nil {
		return nil, err
	}

	cli := shfmt.New().Binary()

	size, err := cli.Size(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the size of a binary: %w", err)
	}

	files := directory.NewFiles(ctx, d.WithFile(binary, cli))

	defer func() { err = errors.Join(err, files.Close()) }()

	contents, err := fs.ReadFile(files, binary)
	if err != nil {
		return nil, fmt.Errorf("read a binary: %w", err)
	}

	if len(contents) != size {
		wrong = append(wrong, fmt.Sprintf("a binary of %d bytes reads as %d", size, len(contents)))
	}

	if testErr := fstest.TestFS(files, plain, script, link, binary); testErr != nil {
		wrong = append(wrong, fmt.Sprintf("read as an fs.FS: %v", testErr))
	}

	return wrong, nil
}

// edited returns cs, what Dagger makes of a case's edits, for Judge.
func edited(cs *core.Changeset) treetest.Edited {
	return treetest.Edited{
		Changes: directory.Changes{Changeset: cs},
		Runs: func(ctx context.Context, name string) (bool, error) {
			stat, err := cs.After().Stat(ctx, name)
			if err != nil {
				return false, err
			}

			mode, err := stat.Permissions(ctx)

			return mode&executable != 0, err
		},
	}
}

// filesOf returns a directory of files, each by its path with its contents.
func filesOf(files map[string]string) *core.Directory {
	d := core.NewDirectory()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		d = d.WithNewFile(name, files[name])
	}

	return d
}
