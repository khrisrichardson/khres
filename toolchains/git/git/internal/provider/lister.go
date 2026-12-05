// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package provider fetches upstream versions straight from the remote.
package provider

import (
	"context"

	"github.com/go-git/go-git/v5/plumbing"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
)

// Lister fetches the references of a Git repository.
type Lister interface {
	List(ctx context.Context, g *v1alpha1.GitRepository) ([]*plumbing.Reference, error)
}
