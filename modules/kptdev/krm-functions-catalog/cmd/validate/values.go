// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/krm-functions-catalog-validate/internal/dagger"
)

// valuesFiles is what Values reads: the pins, and .gitattributes, which says
// which files are generated.
var valuesFiles = declaration.Files{
	Inputs: []string{khrespins.Files, declaration.AttributesFiles},
}

// Values fails when a kpt-set setter writes two values.
//
// A setter names one source, which is resolved once and written into every
// value that names it, so every value that names a setter holds what it last
// resolved. Two values for one setter mean a pin was written by something else
// since, such as a tool module generated at a package's newest version, and
// resolving the setter again brings it back in step. It reads the pins that
// follow their sources: every hand-written YAML file but those .krmignore leaves
// alone, such as examples that keep stale pins on purpose. A generated file's
// pins follow the files it is generated from, and its own stale check holds it
// to them.
// Its receipt examines each of those files holding a pin, and finds, for each
// setter that writes more than one value, each value, at the first file that
// holds it.
// +check
func (*KrmFunctionsCatalogValidate) Values(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "krm-functions-catalog-validate values", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, valuesFiles)
		if err != nil {
			return err
		}

		pins, err := authoredPins(ctx, src)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, pinFiles(pins)...)
		judge(run, "setter-writes-values", divergent(pins))

		return nil
	})
}

// divergent returns, for each setter that writes more than one value among
// pins, each value and where it is written, in the setter's order, then the
// value's.
func divergent(pins []khrespins.Pin) []finding {
	where := map[string]map[string][]string{}
	for _, p := range pins {
		if where[p.Setter] == nil {
			where[p.Setter] = map[string][]string{}
		}

		where[p.Setter][p.Pinned()] = append(where[p.Setter][p.Pinned()], p.File)
	}

	var split []finding

	for _, setter := range slices.Sorted(maps.Keys(where)) {
		values := where[setter]
		if len(values) < 2 {
			continue
		}

		for _, v := range slices.Sorted(maps.Keys(values)) {
			split = append(split, finding{
				file: values[v][0],
				message: fmt.Sprintf("${%s} writes %s in %s, one of %d values; resolve it again",
					setter, v, strings.Join(values[v], ", "), len(values)),
			})
		}
	}

	return split
}
