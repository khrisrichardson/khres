// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"dagger/go-validate/internal/dagger"
	gotool "dagger/go-validate/internal/dagger/clients/golang"
)

// toolchain returns the Go toolchain with source, which asks no public host about the
// private modules.
func (v *GoValidate) toolchain(source *dagger.Directory) *gotool.Golang {
	return gotool.New(gotool.GolangOpts{Source: source}).
		WithPrivate(gotool.GolangWithPrivateOpts{Patterns: v.Private, Modules: v.PrivateModules}).
		WithModuleProxy(gotool.GolangWithModuleProxyOpts{
			Proxy: v.ModuleProxy, ChecksumDatabase: v.ChecksumDatabase,
		})
}
