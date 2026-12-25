// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package skips finds the functions a workspace skips that would now run, in any
// tree.
package skips

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The actions a skip names a function for that declares what it reads.
const (
	actionCheck    = "check"
	actionGenerate = "generate"
)

// Stale returns a message for each function of skipped, the functions the
// workspace source skips, that would now run, in the order of their names: every
// Discovery it reads finds something. fetch returns the source of a module from
// elsewhere. The caller imports the packages that register the Discoveries.
func Stale(
	ctx context.Context, source tree.Tree, fetch declarations.Fetch, skipped []skip.Function,
) ([]string, error) {
	declared, err := skippedDeclarations(ctx, source, fetch, skipped)
	if err != nil {
		return nil, err
	}

	var found []string

	for _, name := range slices.Sorted(maps.Keys(declared)) {
		finds, err := discovery.Discover(ctx, source, declared[name].Inputs)
		if err != nil {
			return nil, fmt.Errorf("find what %s reads: %w", name, err)
		}

		if message := staleSkip(name, finds); message != "" {
			found = append(found, message)
		}
	}

	return found, nil
}

// skippedDeclarations returns what each check and generator of skipped, by
// <module>/<function>, declares it reads, as its module's source in source
// declares it, or, for a module from elsewhere, its source as fetch returns
// it. A path below a function, and a function skipped for up, are not among
// them.
func skippedDeclarations(
	ctx context.Context, source tree.Tree, fetch declarations.Fetch, skipped []skip.Function,
) (ownership.Declarations, error) {
	names := map[string][]string{}

	for _, f := range skipped {
		if strings.Contains(f.Name, "/") {
			continue
		}

		names[f.Action] = append(names[f.Action], f.Module+"/"+f.Name)
	}

	declared, err := declarations.Checks(ctx, source, fetch, names[actionCheck], nil)
	if err != nil {
		return nil, err
	}

	if len(names[actionGenerate]) > 0 {
		generators, err := declarations.Generators(ctx, source, fetch, names[actionGenerate])
		if err != nil {
			return nil, err
		}

		maps.Copy(declared, generators)
	}

	return declared, nil
}

// staleSkip returns a message naming the skip of name when found, what each
// Discovery its function reads finds, as Discover returns it, holds
// something for every one: the function would run. It returns "" when its
// function reads no Discovery, or one finds nothing.
func staleSkip(name string, found map[string][]string) string {
	if len(found) == 0 {
		return ""
	}

	standIns := slices.Sorted(maps.Keys(found))
	finds := make([]string, 0, len(standIns))

	for _, s := range standIns {
		if len(found[s]) == 0 {
			return ""
		}

		finds = append(finds, fmt.Sprintf("%s finds %d (%s)", s, len(found[s]),
			strings.Join(found[s], ", ")))
	}

	return fmt.Sprintf("dagger.toml skips %s, but it would now run: %s; remove the skip",
		name, strings.Join(finds, "; "))
}
