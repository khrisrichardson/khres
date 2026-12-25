// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/flag"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
)

const (
	// flagsFile is the Go file Flags writes, in the package that says which
	// flags are taken.
	flagsFile = "modules/dagger/dagger/pkg/dagger/flag/taken.gen.go"
	// flagsGenerator is the generator the file's header names.
	flagsGenerator = "generate/flags"
	// flagsRelease is this module's generated entrypoint configuration, which
	// names the Dagger release its modules target. dagger.toml names it too,
	// but changes far more often, and each change would list the flags again,
	// which compiles Dagger's CLI.
	flagsRelease = ".dagger/modules/generate/internal/dagger/entrypoint/dang.toml"
	// flagsProgram is the directory in Dagger's source of the program that
	// lists the flags: within its module, whose internal packages it imports.
	flagsProgram = "internal/cmd/flags"
	// daggerRepo is the repository of Dagger's CLI.
	daggerRepo = "https://github.com/dagger/dagger"
)

// flagsSource is the program that lists the flags.
//
//go:embed templates/flags.go.tmpl
var flagsSource string

// flagsFiles is what Flags reads, the release whose CLI it lists the flags of,
// and writes. The CLI is fixed by the release, so only a change here changes
// what it writes.
var flagsFiles = declaration.Files{
	Inputs: []string{flagsRelease},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{flagsFile},
	}},
}

// Flags writes the flags Dagger's CLI has taken for its own.
//
// dagger call makes a flag of each argument of a function, and stops at one
// whose name the CLI already has. The names come from the CLI's own command
// tree, by a program built with the source of the release the workspace's
// modules target, since the CLI lists only the flags it does not hide, and a
// hidden one is taken too. The package it writes them to is where a check and a
// generator read them, so neither keeps a list of its own. Its stale check
// fails when the release's CLI has other flags than the file lists.
// +generate
func (*Generate) Flags(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, flagsFiles, &cs, &err)

	src := flagsFiles.Source(ws)

	config, err := src.File(flagsRelease).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", flagsRelease, err)
	}

	version, err := daggertoml.EntrypointVersion(config)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", flagsRelease, err)
	}

	source := core.Git(daggerRepo).Tag(version).Tree().
		WithNewFile(flagsProgram+"/main.go", flagsSource)

	names, err := gotool.New(gotool.GolangOpts{Source: source}).
		Run().
		WithExec([]string{"./" + flagsProgram}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the flags of dagger %s: %w", version, err)
	}

	code, err := flag.Source(flagsGenerator, version, strings.Fields(names))
	if err != nil {
		return nil, fmt.Errorf("dagger %s: %w", version, err)
	}

	return src.WithNewFile(flagsFile, code).Changes(src), nil
}
