// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
)

// npmLatest returns the version the latest dist-tag of the npm package name
// names, which must provide the executable bin unless bin is "".
func npmLatest(ctx context.Context, name, bin string) (string, error) {
	doc, err := (&registry.Registry{}).Document(ctx, name)
	if err != nil {
		return "", err
	}

	version, err := doc.Latest(bin)
	if err != nil {
		return "", fmt.Errorf("npm package %s: %w", name, err)
	}

	return version, nil
}
