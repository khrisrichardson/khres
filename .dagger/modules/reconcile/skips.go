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

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	declarationsdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/reconcile/internal/dagger"
)

// skipsFiles is what Skips reads: every file, since what a skipped function's
// Discoveries find may be any, and the modules, whose functions the skips
// name and whose declarations say what each reads.
var skipsFiles = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// The actions a skip names a function for that declares what it reads.
const (
	actionCheck    = "check"
	actionGenerate = "generate"
)

// Skips fails when a function dagger.toml skips would now run.
//
// A workspace skips a check or a generator that has nothing to examine, since
// one whose Discoveries find nothing is refused rather than run to pass. The
// skip stays declared by hand, but nothing else notices when its reason goes:
// add a cluster template, and the skip goes on suppressing a check that now
// has something to examine. So each function a skip names whole is held to
// its reason: when every Discovery it reads finds something, it would run,
// and Skips fails naming the skip and what each finds. A function that reads
// no Discovery is skipped for some other reason, which this cannot judge, and
// a path below a function, such as a generator's stale check, skips the check
// and not what it examines. Its receipt examines dagger.toml, and finds each
// skip whose function would now run, at dagger.toml.
// +check
func (*Reconcile) Skips(ctx context.Context, ws *dagger.Workspace) error {
	workspace := skipsFiles.Workspace(ws)
	source := treedirectory.Tree{Directory: skipsFiles.Source(ws)}

	return keep(ctx, "reconcile skips", func(run *sarif.Run) error {
		skipped, err := skip.Skipped(ctx, workspace)
		if err != nil {
			return err
		}

		declared, err := skippedDeclarations(ctx, source, declarationsdirectory.Fetch, skipped)
		if err != nil {
			return err
		}

		var found []finding

		for _, name := range slices.Sorted(maps.Keys(declared)) {
			finds, err := discovery.Discover(ctx, source, declared[name].Inputs)
			if err != nil {
				return err
			}

			if message := stale(name, finds); message != "" {
				found = append(found, finding{declaration.Config, "skip-would-run", message})
			}
		}

		outcome.Reported(run, outcome.KindFile, declaration.Config)
		judge(run, found)

		return nil
	})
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

// stale returns a message naming the skip of name when found, what each
// Discovery its function reads finds, as Discover returns it, holds
// something for every one: the function would run. It returns "" when its
// function reads no Discovery, or one finds nothing.
func stale(name string, found map[string][]string) string {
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
