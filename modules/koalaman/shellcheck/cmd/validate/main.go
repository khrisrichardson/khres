// Package main is a Dagger module that checks every hand-written shell script
// of the workspace with ShellCheck.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/collection"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"

	"dagger/shellcheck-validate/internal/dagger"
	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
	"dagger/shellcheck-validate/internal/dagger/clients/shfmt"
)

// ShellcheckValidate checks the workspace's shell scripts with ShellCheck.
type ShellcheckValidate struct{}

// scriptsFiles is what the check of each script reads: the script, and
// ShellCheck's configuration.
var scriptsFiles = declaration.Files{
	Collection: script.Files,
	Inputs:     []string{"**/.shellcheckrc"},
}

// Scripts returns the workspace's hand-written shell scripts, each checked by
// a check of its own that holds only the script.
func (*ShellcheckValidate) Scripts(ctx context.Context, ws *dagger.Workspace) (*Scripts, error) {
	paths, root, err := collection.Root(ctx, ws, scriptsFiles)
	if err != nil {
		return nil, err
	}

	return &Scripts{Paths: paths, Root: root}, nil
}

// Scripts are the workspace's hand-written shell scripts, keyed by path.
// +collection
type Scripts struct {
	// Paths are the scripts' paths, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any script's check may read.
	Root *dagger.Directory
}

// Script returns the shell script at path.
// +get
func (s *Scripts) Script(ctx context.Context, path string) (*Script, error) {
	source, err := collection.Source(ctx, s.Root, scriptsFiles, path)
	if err != nil {
		return nil, err
	}

	return &Script{Path: path, Source: source}, nil
}

// Script is one shell script.
type Script struct {
	// Path is the script's path, relative to the workspace.
	Path string
	// Source holds the script and ShellCheck's configuration.
	Source *dagger.Directory
}

// Lint fails when ShellCheck finds a problem in the script.
//
// The script is checked only when shfmt takes it for one, by its extension or
// by a shebang on its first line that names a shell.
// +check
func (s *Script) Lint(ctx context.Context) error {
	files, err := shfmt.New().Files(ctx, s.Source)
	if err != nil {
		return err
	}

	if len(files) == 0 {
		return nil
	}

	_, err = shellcheck.New(shellcheck.ShellcheckOpts{Source: s.Source}).
		WithExec(files).
		Ctr().
		Sync(ctx)

	return declaration.Explain(err)
}
