// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/generate"
)

// frameworksFiles is what Frameworks reads: each tool module's record, and the
// env.yaml beside it that pins the version whose imports it reads.
var frameworksFiles = declaration.Files{Inputs: []string{"**/" + record.File, "**/env.yaml"}}

// Frameworks fails when a tool module's record names a framework its CLI does not use.
//
// It fails too when it could not read a record or the CLI's imports.
//
// generate tool finds a CLI's framework from what the CLI's own
// packages import, cobra, kingpin or neither, and records it in the module's
// tool.yaml, from which the module's bindings are written. A later release
// can change framework, and the pin transformers move the version the module
// installs without writing it again, so this has the generate module read the
// imports again, at the version env.yaml pins.
// +check
func (*Validate) Frameworks(ctx context.Context, ws *dagger.Workspace) error {
	src := frameworksFiles.Source(ws)

	return keep(ctx, "validate frameworks", func(run *sarif.Run) error {
		return frameworks(ctx, src, run)
	})
}

// frameworks fills run with each tool module record of src, and each that
// names a framework its CLI does not use, and returns why it could not run, if
// it could not.
func frameworks(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	files, err := src.Glob(ctx, "**/"+record.File)
	if err != nil {
		return fmt.Errorf("find %s files: %w", record.File, err)
	}

	wrong := make([]string, len(files))

	g, ctx := errgroup.WithContext(ctx)
	for i, file := range files {
		g.Go(func() error {
			msg, ferr := framework(ctx, src, file)
			if ferr != nil {
				return fmt.Errorf("%s: %w", file, ferr)
			}

			wrong[i] = msg

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return err
	}

	var found []checks.Finding

	for i, msg := range wrong {
		if msg != "" {
			found = append(found, checks.Finding{
				URI: files[i], Rule: "framework-differs",
				Message: msg + ": write the module again with generate tool",
			})
		}
	}

	outcome.Reported(run, outcome.KindFile, files...)
	judge(run, found)

	return nil
}

// framework returns why the record at file in src names the wrong framework, or
// "" when its CLI's own packages import the one it names.
func framework(ctx context.Context, src *dagger.Directory, file string) (string, error) {
	contents, err := src.File(file).Contents(ctx)
	if err != nil {
		return "", err
	}

	r, err := record.Parse(contents)
	if err != nil {
		return "", err
	}
	// An npm CLI is not Go, so no Go framework is read from it.
	install, err := r.Install.Name()
	if err != nil || install == record.InstallNpm {
		return "", err
	}

	recorded, err := r.Framework.Name()
	if err != nil {
		return "", err
	}

	found, err := generate.New().Framework(ctx, src, path.Dir(file))
	if err != nil {
		return "", err
	}

	if found == recorded {
		return "", nil
	}

	return fmt.Sprintf("records %s, but %s imports %s",
		recorded, r.CLI.Pkg, describeFramework(found)), nil
}

// describeFramework says what a CLI whose packages show framework imports.
func describeFramework(framework string) string {
	if framework == record.Flag {
		return "neither cobra nor kingpin"
	}

	return framework
}
