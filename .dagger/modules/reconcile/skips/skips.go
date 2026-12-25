// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package skips judges whether a function a workspace skips would now run, for the
// module's Skips check, from any tree. Which functions it skips, its caller says.
package skips

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/skip"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The actions a skip names a function for that declares what it reads.
const (
	actionCheck    = "check"
	actionGenerate = "generate"
)

// Files is what the check reads: every file, since what a skipped function's Discoveries
// find may be any, and the modules, whose functions the skips name and whose
// declarations say what each reads.
var Files = declaration.Files{Inputs: declaration.AllFiles, DaggerModules: true}

// Check is the check as a value.
var Check = &checks.Check{
	Name:  "reconcile skips",
	Files: model.Files(Files),
	Needs: "Dagger's list of the functions the workspace skips",
}

// Judge returns the judgment of skipped, the functions the workspace source skips: it
// examines dagger.toml, and finds there each that would now run. fetch returns the
// source of a module from elsewhere. Its error is why it could not judge a skip.
func Judge(
	ctx context.Context, source tree.Tree, fetch declarations.Fetch, skipped []skip.Function,
) (*checks.Judgment, error) {
	found, err := stale(ctx, source, fetch, skipped)
	if err != nil {
		return nil, err
	}

	judgment := &checks.Judgment{
		Kind: outcome.KindFile, Examined: []string{declaration.Config},
	}

	for _, message := range found {
		judgment.Found = append(judgment.Found, checks.Finding{
			URI: declaration.Config, Rule: "skip-would-run", Message: message,
		})
	}

	return judgment, nil
}

// stale returns a message for each function of skipped, the functions the
// workspace source skips, that would now run, in the order of their names: every
// Discovery it reads finds something. fetch returns the source of a module from
// elsewhere. The caller imports the packages that register the Discoveries.
func stale(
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
