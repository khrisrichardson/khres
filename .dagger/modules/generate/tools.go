// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"io/fs"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/generate/internal/dagger"
	"dagger/generate/tools"
)

// toolsFiles is what Tools reads and writes.
var toolsFiles = tools.Files

// Tools writes each tool module from its tool.yaml and the current templates.
//
// Tool records each module in tool.yaml, so a change to the templates
// reaches every module written from them, not only the next one. It rewrites
// the files the templates own: the Go sources, .gitignore, and a
// .gitattributes that marks each of them linguist-generated. A
// new module also gets what it starts from, which others own once written: a
// dagger-module.toml, which the SDK fills in; a go.mod and go.sum, tidied, which
// dependency updates move; and, for a project without one, a README saying what
// the tool is and how the module installs it. It leaves alone pinned.go, which
// Tool writes and the pin transformers keep current, and an npm CLI's
// package.json and package-lock.json, which its module's Lock writes, and
// overrides.json, which its Overrides writes. Its stale check fails when a
// module has drifted from its templates.
// +generate
func (*Generate) Tools(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, toolsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, toolsFiles)
	if err != nil {
		return nil, err
	}

	runner, err := goRunner(ctx)
	if err != nil {
		return nil, err
	}

	var opened []*treedirectory.Files

	defer func() {
		for _, files := range opened {
			err = errors.Join(err, files.Close())
		}
	}()

	return edited(ctx, tools.Generator(
		func(ctx context.Context, edits tree.Edits) (fs.FS, error) {
			cs, err := treedirectory.Edit(ctx, src, edits)
			if err != nil {
				return nil, err
			}

			opened = append(opened, treedirectory.NewFiles(ctx, cs.After()))

			return opened[len(opened)-1], nil
		}), src, runner)
}
