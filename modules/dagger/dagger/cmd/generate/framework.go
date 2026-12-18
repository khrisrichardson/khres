// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	record "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/cli"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"

	"dagger.io/dagger/core"

	gotool "dagger/dagger-generate/internal/dagger/clients/golang"
)

// discoverFramework returns the framework t's CLI reads its commands with,
// from what its own packages, those of its repository's modules, import at the
// pinned commit.
func discoverFramework(ctx context.Context, t *toolchain) (string, error) {
	out, err := gotool.New(gotool.GolangOpts{Source: core.Git(t.Repo).Commit(t.Commit).Tree()}).
		WithWorkDir(t.Module).
		WithEnv("GOWORK", "off").
		List().
		WithExec([]string{"-deps", t.Pkg}).
		Stdout(ctx)
	if err != nil {
		return "", fmt.Errorf("list the imports of %s: %w", t.Pkg, err)
	}

	imports, err := golist.OwnImports(out)
	if err != nil {
		return "", fmt.Errorf("read the imports of %s: %w", t.Pkg, err)
	}

	framework, err := record.FrameworkOf(imports)
	if err != nil {
		return "", fmt.Errorf("%s: %w: pass the framework", t.Pkg, err)
	}

	return framework, nil
}
