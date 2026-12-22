// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directory reads which files of a Dagger Directory its .gitattributes
// marks linguist-generated, as the attributes package reads a tree.Tree, so a
// Dagger function can filter them out of the Directory it passes on.
//
// It rests on attributes and the declaration model.
package directory

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes"
)

// WithoutGenerated returns dir without the files its .gitattributes marks
// linguist-generated. A tree with no .gitattributes, or one that marks
// nothing, has no generated files, so it is returned whole.
func WithoutGenerated(ctx context.Context, dir *core.Directory) (*core.Directory, error) {
	ok, err := dir.Exists(ctx, model.Attributes)
	if err != nil {
		return nil, fmt.Errorf("look for %s: %w", model.Attributes, err)
	}

	if !ok {
		return dir, nil
	}

	attrs, err := dir.File(model.Attributes).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", model.Attributes, err)
	}

	patterns := attributes.Generated(attrs)
	if len(patterns) == 0 {
		return dir, nil
	}

	return dir.Filter(core.DirectoryFilterOpts{Exclude: patterns}), nil
}

// Authored returns the files in dir matching pattern that no generator
// writes: the ones a formatter or linter should look at.
func Authored(ctx context.Context, dir *core.Directory, pattern string) ([]string, error) {
	authored, err := WithoutGenerated(ctx, dir)
	if err != nil {
		return nil, err
	}

	files, err := authored.Glob(ctx, pattern)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", pattern, err)
	}

	return files, nil
}

// AuthoredYAML returns the YAML files of dir that no generator writes, the
// .yaml files and then the .yml.
func AuthoredYAML(ctx context.Context, dir *core.Directory) ([]string, error) {
	var out []string

	for _, pattern := range model.YAMLFiles {
		files, err := Authored(ctx, dir, pattern)
		if err != nil {
			return nil, err
		}

		out = append(out, files...)
	}

	return out, nil
}
