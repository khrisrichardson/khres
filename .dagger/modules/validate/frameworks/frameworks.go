// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package frameworks judges whether each tool module's record names the framework
// its CLI reads its commands with, for the module's Frameworks check, from any
// tree. Which framework a CLI uses, it asks of its caller.
package frameworks

import (
	"context"
	"fmt"
	"path"

	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// Inputs are the files Judge and its Finder read: each tool module's record, and
// the pinned.go beside it that pins the version whose imports say the framework.
var Inputs = []string{"**/" + cli.File, "**/pinned.go"}

// Check is the check as a value.
var Check = &checks.Check{
	Name:  "validate frameworks",
	Files: model.Files{Inputs: Inputs},
	Needs: "the generate module, which reads what each CLI imports",
}

// Finder returns the framework of the CLI of the tool module at module, from what
// its own packages import at the version the module pins: cobra, kingpin, kong or flag.
type Finder func(ctx context.Context, module string) (string, error)

// Judge returns the judgment of each tool module's record in source: it finds each
// that names another framework than find does. It fails when it can't read a record
// or find a framework, naming the record. It asks find of no npm CLI, which is not
// Go.
func Judge(ctx context.Context, source tree.Tree, find Finder) (*checks.Judgment, error) {
	files, err := source.Glob(ctx, "**/"+cli.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", cli.File, err)
	}

	wrong := make([]string, len(files))

	g, ctx := errgroup.WithContext(ctx)
	for i, file := range files {
		g.Go(func() (err error) {
			if wrong[i], err = differs(ctx, source, file, find); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	judgment := &checks.Judgment{Kind: outcome.KindFile, Examined: files}

	for i, message := range wrong {
		if message != "" {
			judgment.Found = append(judgment.Found, checks.Finding{
				URI: files[i], Rule: "framework-differs",
				Message: message + ": write the module again with generate tool",
			})
		}
	}

	return judgment, nil
}

// differs returns why the record at file in source names the wrong framework, or ""
// when its CLI's own packages import the one it names.
func differs(
	ctx context.Context, source tree.Tree, file string, find Finder,
) (string, error) {
	contents, err := source.Contents(ctx, file)
	if err != nil {
		return "", err
	}

	record, err := cli.Parse(contents)
	if err != nil {
		return "", err
	}

	install, err := record.Install.Name()
	if err != nil || install == cli.InstallNpm {
		return "", err
	}

	recorded, err := record.Framework.Name()
	if err != nil {
		return "", err
	}

	found, err := find(ctx, path.Dir(file))
	if err != nil || found == recorded {
		return "", err
	}

	return fmt.Sprintf("records %s, but %s imports %s",
		recorded, record.CLI.Pkg, imported(found)), nil
}

// imported says what a CLI whose packages show framework imports.
func imported(framework string) string {
	if framework == cli.Flag {
		return "none of cobra, kingpin and kong"
	}

	return framework
}
