// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/dagger-validate/internal/dagger"
)

// skipsFiles is what Skips reads: the workspace's configuration, which sets
// the skips, and the modules, whose functions they name.
var skipsFiles = declaration.Files{Inputs: declaration.ModuleFiles, DaggerModules: true}

// Skips fails when a skip in dagger.toml names no function of its module.
//
// It fails too when it could not read the configuration or the modules.
//
// A module's check.skip, generate.skip or up.skip removes the functions it
// names from what the workspace checks, generates or serves. One that names
// no function, after a rename or a removal, removes nothing and says nothing,
// so each must name a function of its module's main object, by name. Dagger
// does not report such a pattern itself (dagger/dagger#15629); this check is
// removed once it does. Its receipt examines dagger.toml and finds each such
// skip.
// +check
func (*DaggerValidate) Skips(ctx context.Context, ws *dagger.Workspace) error {
	workspace := skipsFiles.Workspace(ws)

	return keep(ctx, "dagger-validate skips", func(run *sarif.Run) error {
		_, err := skip.Skipped(ctx, workspace)

		return judgeSkips(run, err)
	})
}

// judgeSkips fills run from err, what skip.Skipped returned: the
// configuration examined, and each skip that names no function, or why it
// could not run when err is anything else.
func judgeSkips(run *sarif.Run, err error) error {
	unnamed, ok := errors.AsType[*skip.UnnamedError](err)
	if err != nil && !ok {
		return err
	}

	var found []finding

	if ok {
		for _, s := range unnamed.Skips {
			found = append(found, finding{file: declaration.Config, message: skip.Unnamed(s)})
		}
	}

	outcome.Reported(run, outcome.KindFile, declaration.Config)
	judge(run, "skip-names-no-function", found)

	return nil
}
