// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/private"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/proxy"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/go-generate/internal/dagger"
	gotool "dagger/go-generate/internal/dagger/clients/golang"
)

// toolchain returns what gives the Go toolchain a source to run in, or none for nil. It
// asks no public host about a module that workspace's update policy names as private, and
// reads the others where the policy says.
func (g *GoGenerate) toolchain(
	ctx context.Context, workspace *dagger.Directory,
) (func(source *dagger.Directory) *gotool.Golang, error) {
	source := treedirectory.Tree{Directory: workspace}

	kept, err := private.Of(ctx, source)
	if err != nil {
		return nil, err
	}

	hosts, err := proxy.Of(ctx, source)
	if err != nil {
		return nil, err
	}

	return func(source *dagger.Directory) *gotool.Golang {
		return gotool.New(gotool.GolangOpts{Source: source}).
			WithPrivate(gotool.GolangWithPrivateOpts{Patterns: kept, Modules: g.PrivateModules}).
			WithModuleProxy(gotool.GolangWithModuleProxyOpts{
				Proxy: hosts.Proxy, ChecksumDatabase: hosts.ChecksumDatabase,
			})
	}, nil
}
