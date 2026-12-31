// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/private"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/proxy"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/controller-gen-transform/internal/dagger"
	"dagger/controller-gen-transform/internal/dagger/clients/golang"
)

// toolchain returns the Go toolchain with source, which reads modules where source's update
// policy says, and asks no public host about those that it names as private.
func toolchain(ctx context.Context, source *dagger.Directory) (*golang.Golang, error) {
	stated := treedirectory.Tree{Directory: source}

	kept, err := private.Of(ctx, stated)
	if err != nil {
		return nil, err
	}

	hosts, err := proxy.Of(ctx, stated)
	if err != nil {
		return nil, err
	}

	return golang.New(golang.GolangOpts{Source: source}).
		WithPrivate(golang.GolangWithPrivateOpts{Patterns: kept}).
		WithModuleProxy(golang.GolangWithModuleProxyOpts{
			Proxy: hosts.Proxy, ChecksumDatabase: hosts.ChecksumDatabase,
		}), nil
}
