// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"
)

const (
	// goModFile is a Go module's go.mod.
	goModFile = "go.mod"
	// goSumFile holds the checksums of what a go.mod requires.
	goSumFile = "go.sum"
)

// WithReplacesFor returns mod, the go.mod of the module in dir, with the
// workspace replaces of what it requires among mods, the workspace's go.mod
// files by their directories, which it records mod in.
func WithReplacesFor(mods map[string]string, dir, mod string) (string, error) {
	mods[dir] = mod

	replaces, err := ReplacesFor(dir, mods)
	if err != nil {
		return "", err
	}

	return WithReplaces(mod, replaces), nil
}

// WithGoMod returns dir, the files of the module at directory at in base, the
// workspace, with mod as its go.mod, tidied, and the go.sum tidying writes,
// which is none for a module that requires nothing.
// tidy returns what go mod tidy -e changes, run in that directory of source,
// outside any go.work, as Dagger builds the module, so the repository's modules
// its go.mod replaces with a directory are there. Tidying tolerates the SDK
// packages a module's generated code adds later. The replaces are written from
// what mod requires before tidying and again after.
func WithGoMod(
	ctx context.Context, base, dir *core.Directory, at, mod string,
	tidy func(source *core.Directory) *core.Changeset,
) (*core.Directory, error) {
	mods, err := GoModContents(ctx, base)
	if err != nil {
		return nil, err
	}

	if mod, err = WithReplacesFor(mods, at, mod); err != nil {
		return nil, err
	}

	source := base.WithDirectory(at, dir.WithNewFile(goModFile, mod))
	tidied := source.WithChanges(tidy(source)).Directory(at)

	if mod, err = tidied.File(goModFile).Contents(ctx); err != nil {
		return nil, fmt.Errorf("tidy %s: %w", at, err)
	}

	if mod, err = WithReplacesFor(mods, at, mod); err != nil {
		return nil, err
	}

	dir = dir.WithNewFile(goModFile, mod)

	sums, err := tidied.Exists(ctx, goSumFile)
	if err != nil {
		return nil, fmt.Errorf("tidy %s: %w", at, err)
	}

	if !sums {
		return dir.WithoutFile(goSumFile), nil
	}

	return dir.WithFile(goSumFile, tidied.File(goSumFile)), nil
}
