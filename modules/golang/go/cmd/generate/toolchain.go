// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/private"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/go-generate/internal/dagger"
	gotool "dagger/go-generate/internal/dagger/clients/golang"
)

// toolchain returns what gives the Go toolchain a source to run in, or none for nil. It
// asks no public host about a module that workspace's update policy names as private.
func toolchain(
	ctx context.Context, workspace *dagger.Directory,
) (func(source *dagger.Directory) *gotool.Golang, error) {
	kept, err := private.Of(ctx, treedirectory.Tree{Directory: workspace})
	if err != nil {
		return nil, err
	}

	return func(source *dagger.Directory) *gotool.Golang {
		golang := gotool.New(gotool.GolangOpts{Source: source})
		if kept == "" {
			return golang
		}

		return golang.WithEnv(private.Variable, kept)
	}, nil
}
