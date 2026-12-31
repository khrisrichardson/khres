// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package paths judges whether each path a workspace's generators and checks name is
// there, for the module's Paths check, from any tree. Which generators and checks there
// are, its caller says.
package paths

import (
	"context"
	"fmt"
	"maps"
	"path"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Files is what the check reads: every file, since a declaration may name any, and the
// modules, whose generators and checks Dagger finds.
var Files = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Check is the check as a value.
var Check = &checks.Check{
	Name:  "reconcile paths",
	Files: model.Files(Files),
	Needs: "Dagger's list of the workspace's generators and checks",
}

// Own returns those of declared, by <module>/<function>, whose module is the workspace source's
// own, as its dagger.toml says. Another repository holds a pinned module to the paths it names,
// and it may name one that not every workspace has.
func Own(
	ctx context.Context, source tree.Tree, declared ownership.Declarations,
) (ownership.Declarations, error) {
	config, err := source.Contents(ctx, declaration.Config)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", declaration.Config, err)
	}

	elsewhere, err := daggertoml.Elsewhere(config)
	if err != nil {
		return nil, fmt.Errorf("find the pinned modules: %w", err)
	}

	own := maps.Clone(declared)
	maps.DeleteFunc(own, func(name string, _ model.Files) bool {
		module, _, _ := strings.Cut(name, "/")

		return elsewhere[module] != ""
	})

	return own, nil
}

// Judge returns the judgment of the literal paths declared, what each generator and
// check declares by its name, names: it finds each that is not in source, at the path.
// The judgment examines those that are files there, or not there, and directories are
// the rest, which the check examined too. Its error is why it could not look.
func Judge(
	ctx context.Context, source tree.Tree, declared ownership.Declarations,
) (judgment *checks.Judgment, directories []string, err error) {
	named, missing, err := discovery.Unmatched(ctx, source, declared)
	if err != nil {
		return nil, nil, err
	}

	held, err := source.Glob(ctx, "**")
	if err != nil {
		return nil, nil, fmt.Errorf("find the directories: %w", err)
	}

	files, directories := byKind(named, held)
	judgment = &checks.Judgment{Kind: outcome.KindFile, Examined: files}

	for _, m := range missing {
		judgment.Found = append(judgment.Found, checks.Finding{
			URI: m.Path, Rule: "path-not-there", Message: m.Error(),
		})
	}

	return judgment, directories, nil
}

// byKind returns the files among named, literal paths, and the directories, by
// held, every path of the workspace as Glob lists them, a directory
// with a slash at its end. A path that is not there counts as a file.
func byKind(named, held []string) (files, directories []string) {
	isDirectory := map[string]bool{".": true}

	for _, p := range held {
		if dir, ok := strings.CutSuffix(p, "/"); ok {
			isDirectory[dir] = true
		}
	}

	for _, p := range named {
		if isDirectory[path.Clean(p)] {
			directories = append(directories, p)
		} else {
			files = append(files, p)
		}
	}

	return files, directories
}
