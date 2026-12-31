// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/pins/internal/dagger"
	gotool "dagger/pins/internal/dagger/clients/golang"
)

// toolchain returns the Go toolchain with source, which asks no public host about the
// modules that rules names as private, and reads the others where rules says.
func (p *Pins) toolchain(source *dagger.Directory, rules *policy.Policy) *gotool.Golang {
	return gotool.New(gotool.GolangOpts{Source: source}).
		WithPrivate(gotool.GolangWithPrivateOpts{
			Patterns: rules.Env.GoPrivate, Modules: p.PrivateModules,
		}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: rules.Env.GoProxy, ChecksumDatabase: rules.Env.GoSumDB,
		})
}

// unverifiedID names the note of a workspace that has Go check no module by a checksum
// database.
const unverifiedID = "checksum-database-off"

// noteUnverified notes on run that source's update policy turns the checksum database off,
// when it does.
func noteUnverified(ctx context.Context, run *sarif.Run, source tree.Tree) error {
	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return err
	}

	if rules.Env.SumDBOff() {
		note(run, unverifiedID, policy.GoSumDB+" is off in "+policy.File+": what go.sum doesn't have "+
			"yet of a Go module is taken as the module proxy gives it, and nothing else vouches for it")
	}

	return nil
}
