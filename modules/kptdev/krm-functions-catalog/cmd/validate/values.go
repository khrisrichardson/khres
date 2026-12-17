// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"

	"dagger/krm-functions-catalog-validate/internal/dagger"
)

// valuesFiles is what Values reads: the pins, and .gitattributes, which says
// which files are generated.
var valuesFiles = workspace.Files{
	Inputs: []string{workspace.PinnedFiles, workspace.Attributes},
}

// Values fails when a kpt-set setter writes two values.
//
// A setter names one source, which is resolved once and written into every
// value that names it, so every value that names a setter holds what it last
// resolved. Two values for one setter mean a pin was written by something else
// since, such as a toolchain generated at a package's newest version, and
// resolving the setter again brings it back in step. It reads the pins that
// follow their sources: every hand-written YAML file but those .krmignore leaves
// alone, such as examples that keep stale pins on purpose. A generated file's
// pins follow the files it is generated from, and its own stale check holds it
// to them.
// +check
func (*KrmFunctionsCatalogValidate) Values(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, valuesFiles)
	if err != nil {
		return err
	}

	src, err = workspace.WithoutGenerated(ctx, src)
	if err != nil {
		return err
	}

	pins, err := workspace.Pins(ctx, src)
	if err != nil {
		return err
	}

	if split := divergent(pins); len(split) > 0 {
		return fmt.Errorf("these setters write more than one value; resolve them again:\n%s",
			strings.Join(split, "\n"))
	}

	return nil
}

// divergent returns, for each setter that writes more than one value among
// pins, the setter and where it writes each value, in the setter's order.
func divergent(pins []workspace.Pin) []string {
	where := map[string]map[string][]string{}
	for _, p := range pins {
		if where[p.Setter] == nil {
			where[p.Setter] = map[string][]string{}
		}

		where[p.Setter][p.Pinned()] = append(where[p.Setter][p.Pinned()], p.File)
	}

	var split []string

	for _, setter := range slices.Sorted(maps.Keys(where)) {
		values := where[setter]
		if len(values) < 2 {
			continue
		}

		split = append(split, fmt.Sprintf("${%s}:", setter))
		for _, v := range slices.Sorted(maps.Keys(values)) {
			split = append(split, fmt.Sprintf("  %s in %s", v, strings.Join(values[v], ", ")))
		}
	}

	return split
}
