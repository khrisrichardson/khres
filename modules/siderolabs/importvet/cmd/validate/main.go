// Package main is a Dagger module that checks the workspace's packages against
// its import rules with importvet.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"slices"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/importvet-validate/internal/dagger"
	"dagger/importvet-validate/internal/dagger/clients/importvet"
)

// config is the name of an importvet rule file.
const config = ".importvet.yaml"

// ImportvetValidate checks the workspace's import rules with importvet.
type ImportvetValidate struct{}

// importsFiles is what Imports reads: the rule files, and the Go packages they
// govern.
var importsFiles = declaration.Files{
	Inputs: slices.Concat(gomodule.PackageFiles, []string{"**/.importvet.yaml"}),
}

// Imports fails when a package imports a path an .importvet.yaml rule denies.
//
// The import may be direct, or through any of the package's dependencies.
// importvet reads the rule files at and below the directory it runs in, so it
// runs in each Go module that holds one. A rule file outside every Go module
// governs nothing, and fails the check.
// +check
func (*ImportvetValidate) Imports(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, importsFiles)
	if err != nil {
		return err
	}

	mods, err := workspace.GoModules(ctx, src)
	if err != nil {
		return err
	}

	configs, err := src.Glob(ctx, "**/"+config)
	if err != nil {
		return fmt.Errorf("find %s files: %w", config, err)
	}

	ruled, err := governed(configs, mods)
	if err != nil {
		return err
	}

	return workspace.Each(ctx, ruled, func(ctx context.Context, t workspace.GoModule) error {
		_, err := importvet.New(importvet.ImportvetOpts{
			Source: src,
			Path:   t.Path,
		}).Run(ctx)

		return declaration.Explain(err)
	})
}

// governed returns the modules holding a rule file, and fails on a rule file
// that lies in no module.
func governed(configs []string, mods []workspace.GoModule) ([]workspace.GoModule, error) {
	var (
		ruled []workspace.GoModule
		errs  []error
	)

	for _, c := range configs {
		dir := pathpkg.Dir(c)

		var owner *workspace.GoModule

		for i := range mods {
			m := &mods[i]
			// The innermost module is the one whose packages the file governs.
			if workspace.Within(dir, m.Path) && (owner == nil || len(m.Path) > len(owner.Path)) {
				owner = m
			}
		}

		if owner == nil {
			errs = append(errs, fmt.Errorf("%s: in no Go module, so it governs nothing", c))

			continue
		}

		if !slices.ContainsFunc(ruled, func(m workspace.GoModule) bool { return m.Path == owner.Path }) {
			ruled = append(ruled, *owner)
		}
	}

	return ruled, errors.Join(errs...)
}
