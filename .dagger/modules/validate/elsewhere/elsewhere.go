// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package elsewhere judges whether each tool module that installs its CLI from a
// Wolfi package, and builds it from source for a host Wolfi has no package for, gives
// both one release, for the module's Elsewhere check, from any tree. Which release a
// package's pin names, it asks of its caller.
package elsewhere

import (
	"context"
	"fmt"
	"path"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// Inputs are the files Judge and its Finder read: each tool module's record, and
// the pinned.go beside it that pins the package.
var Inputs = []string{"**/" + cli.File, "**/pinned.go"}

// Check is the check as a value.
var Check = &checks.Check{
	Name:  "validate elsewhere",
	Files: model.Files{Inputs: Inputs},
	Needs: "the generate module, which reads which release each pin names",
}

// Rule is the rule of each finding: a build from source of another release than the
// package pinned beside it ships.
const Rule = "elsewhere-differs"

// Finder returns the tag of the release that the tool module at module pins.
type Finder func(ctx context.Context, module string) (string, error)

// Judge returns the judgment of each tool module's record in source: it finds each
// whose build for other hosts is not of the release find gives. It fails when it can't
// read a record or find a release, naming the record. It asks find only of a module
// that has such a build.
func Judge(ctx context.Context, source tree.Tree, find Finder) (*checks.Judgment, error) {
	files, err := source.Glob(ctx, "**/"+cli.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", cli.File, err)
	}

	judgment := &checks.Judgment{Kind: outcome.KindFile, Examined: files}

	for _, file := range files {
		message, err := differs(ctx, source, file, find)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if message != "" {
			judgment.Found = append(judgment.Found, checks.Finding{
				URI: file, Rule: Rule,
				Message: message + ": run generate/installs, which reads the network, then generate/tools",
			})
		}
	}

	return judgment, nil
}

// differs returns how the build for other hosts that the record at file in source
// names is not of the release its module pins, or "" when it is, or there is none.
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

	if record.Install.Wolfi == nil || record.Install.Wolfi.Elsewhere == nil {
		return "", nil
	}

	pinned, err := find(ctx, path.Dir(file))
	if err != nil {
		return "", err
	}

	switch built := record.Install.Wolfi.Elsewhere; {
	case built.Commit == "":
		return "asks for a build for hosts Wolfi has no package for, and does not say how yet", nil
	case built.Ref != pinned:
		return fmt.Sprintf("builds %s for hosts Wolfi has no package for, but pins the package of %s",
			built.Ref, pinned), nil
	}

	return "", nil
}
