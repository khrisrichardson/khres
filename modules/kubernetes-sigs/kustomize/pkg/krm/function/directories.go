// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package function

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Directories stands, among the patterns a declaration.Files reads, for the
// directory of each KRM function's Go module, and so for every file in it.
const Directories = "krm:functions"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Directories, From: Inputs, Find: directories,
	})
}

// directories returns the directory of the Go module of each KRM function of source,
// as Find finds them.
func directories(ctx context.Context, source tree.Tree) ([]string, error) {
	found, err := Find(ctx, source)
	if err != nil {
		return nil, err
	}

	out := make([]string, 0, len(found))
	for i := range found {
		out = append(out, tree.Exactly(found[i].Module))
	}

	return out, nil
}
