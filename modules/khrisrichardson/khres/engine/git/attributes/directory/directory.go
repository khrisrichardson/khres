// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directory reads which files of a Dagger Directory its .gitattributes
// files mark generated, as the attributes package reads a tree.Tree, so a
// Dagger function can filter them out of the Directory it passes on.
//
// It rests on attributes, tree and tree/directory.
package directory

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// WithoutGenerated returns dir without the files its .gitattributes files mark
// generated: dir itself when they mark none.
func WithoutGenerated(ctx context.Context, dir *core.Directory) (*core.Directory, error) {
	source := treedirectory.Tree{Directory: dir}

	rules, err := attributes.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	files, err := source.Matching(ctx, []string{"**"})
	if err != nil {
		return nil, err
	}

	var generated []string

	for _, file := range files {
		if rules.Generated(file) {
			generated = append(generated, tree.Exactly(file))
		}
	}

	if len(generated) == 0 {
		return dir, nil
	}

	return dir.Filter(core.DirectoryFilterOpts{Exclude: generated}), nil
}

// Authored returns the files in dir matching pattern that no generator
// writes: the ones a formatter or linter should look at.
func Authored(ctx context.Context, dir *core.Directory, pattern string) ([]string, error) {
	return attributes.AuthoredIn(ctx, treedirectory.Tree{Directory: dir}, pattern)
}

// AuthoredYAML returns the YAML files of dir that no generator writes, the
// .yaml files and then the .yml.
func AuthoredYAML(ctx context.Context, dir *core.Directory) ([]string, error) {
	return attributes.AuthoredYAMLIn(ctx, treedirectory.Tree{Directory: dir})
}
