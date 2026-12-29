// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package private says which Go modules a workspace keeps private, so that no public
// host is asked about one: not a module proxy, a checksum database or a database of
// vulnerabilities.
//
// The workspace's update policy names them, as Renovate's env option does, in the form
// of the go command's own GOPRIVATE.
package private

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// File is the file that names a workspace's private modules, from its root. A generator
// that asks for them reads it.
const File = policy.File

// Variable is the go command's variable for them. With it set, Go reads a private module
// from its own host, and never asks a proxy or a checksum database about one.
const Variable = policy.GoPrivate

// Of returns the private modules source's update policy names, as a value of Variable, or
// "" when it names none.
func Of(ctx context.Context, source tree.Tree) (string, error) {
	stated, err := policy.Stated(ctx, source)
	if err != nil {
		return "", err
	}

	return stated.Env.GoPrivate, nil
}
