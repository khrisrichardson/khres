// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/transform/internal/dagger"
	gotool "dagger/transform/internal/dagger/clients/golang"
)

// toolchain returns the Go toolchain with source, which asks no public host about the
// modules that rules names as private, and reads the others where rules says.
func (t *Transform) toolchain(source *dagger.Directory, rules *policy.Policy) *gotool.Golang {
	return gotool.New(gotool.GolangOpts{Source: source}).
		WithPrivate(gotool.GolangWithPrivateOpts{
			Patterns: rules.Env.GoPrivate, Modules: t.PrivateModules,
		}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: rules.Env.GoProxy, ChecksumDatabase: rules.Env.GoSumDB,
		})
}
