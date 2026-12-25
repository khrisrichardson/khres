// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package flags writes the flags Dagger's CLI has taken for its own, for the
// module's Flags generator, from any tree and with any runner of Go.
//
// It rests on toolchain, the command port and Dagger's flag package.
package flags

import (
	"context"
	_ "embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/flag"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"

	"dagger/generate/toolchain"
)

const (
	// File is the Go file Edits writes, in the package that says which flags are
	// taken.
	File = "modules/dagger/dagger/pkg/dagger/flag/taken.gen.go"
	// Release is this module's generated entrypoint configuration, which names the
	// Dagger release its modules target. dagger.toml names it too, but changes far
	// more often, and each change would list the flags again, which compiles
	// Dagger's CLI.
	Release = ".dagger/modules/generate/internal/dagger/entrypoint/dang.toml"

	// Repository is the Git repository of Dagger's CLI, which tags its releases.
	Repository = "https://github.com/dagger/dagger"

	// generator is the generator the file's header names.
	generator = "generate/flags"
	// program is the directory in Dagger's source of the program that lists the
	// flags: within its module, whose internal packages it imports.
	program = "internal/cmd/flags"
)

// programSource is the program that lists the flags.
//
//go:embed flags.go.tmpl
var programSource string

// Files is what Generator reads, the release whose CLI it lists the flags of, and
// writes. The CLI is fixed by the release, so only a change of it changes what
// Generator writes.
var Files = declaration.Files{
	Inputs: []string{Release},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{File},
	}},
}

// Source returns the source of a release of Dagger, with program written to it.
type Source func(ctx context.Context, release string, program tree.Edit) (fs.FS, error)

// Generator returns the generator of the flags Dagger's CLI has taken, which gets
// a release's source from source.
func Generator(source Source) *checks.Generator {
	return &checks.Generator{
		Name:  generator,
		Files: model.Files(Files),
		Edits: func(ctx context.Context, place checks.Place) (tree.Edits, error) {
			return Edits(ctx, place.Tree, place.Runner, source)
		},
	}
}

// Edits returns the edit that writes File for the release t's Release names, whose
// source is source's to give. runner runs Go.
func Edits(
	ctx context.Context, t tree.Tree, runner command.Runner, source Source,
) (tree.Edits, error) {
	config, err := t.Contents(ctx, Release)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", Release, err)
	}

	version, err := daggertoml.EntrypointVersion(config)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", Release, err)
	}

	dagger, err := source(ctx, version, tree.Write(program+"/main.go", programSource))
	if err != nil {
		return nil, fmt.Errorf("get the source of dagger %s: %w", version, err)
	}

	listed, err := runner.Run(ctx, toolchain.Request(dagger, ".",
		// What Git says of the source is no part of the answer.
		"run", "-buildvcs=false", "./"+program))
	if err != nil {
		return nil, fmt.Errorf("list the flags of dagger %s: %w", version, err)
	}

	code, err := flag.Source(generator, version, strings.Fields(listed.Stdout))
	if err != nil {
		return nil, fmt.Errorf("dagger %s: %w", version, err)
	}

	return tree.Edits{tree.Write(File, code)}, nil
}
