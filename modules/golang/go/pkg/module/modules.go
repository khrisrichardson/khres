// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// GoModule is a directory holding a go.mod.
type GoModule struct {
	// Path is the directory, relative to the source root ("." for the root).
	Path string
	// Module is its module path.
	Module string
	// GoVersion is the version its go directive declares, such as 1.27.4.
	GoVersion string
	// Requires are the module paths its require directives name, in the
	// order go.mod writes them.
	Requires []string
}

// GoModules lists the Go modules in src, sorted by path: each go.mod outside a
// vendor directory, as go work use -r finds them.
func GoModules(ctx context.Context, src *core.Directory) ([]GoModule, error) {
	return GoModulesIn(ctx, treedirectory.Tree{Directory: src})
}

// GoModulesIn lists the Go modules of source as GoModules lists those of a
// directory.
func GoModulesIn(ctx context.Context, source tree.Tree) ([]GoModule, error) {
	matches, err := source.Glob(ctx, GoMods)
	if err != nil {
		return nil, fmt.Errorf("find go.mod files: %w", err)
	}

	matches = slices.DeleteFunc(matches, vendored)
	slices.Sort(matches)

	mods := make([]GoModule, 0, len(matches))
	for _, match := range matches {
		contents, err := source.Contents(ctx, match)
		if err != nil {
			return nil, err
		}

		m, err := goModule(match, contents)
		if err != nil {
			return nil, err
		}

		mods = append(mods, m)
	}

	return mods, nil
}

// goModule returns the module whose go.mod, at file, holds contents. A directive
// go.mod lacks leaves its field empty. It parses go.mod laxly, as a dependency's,
// since it reads only the module, go and require directives and a directive
// this golang.org/x/mod does not know yet should not fail it.
func goModule(file, contents string) (GoModule, error) {
	f, err := modfile.ParseLax(file, []byte(contents), nil)
	if err != nil {
		return GoModule{}, fmt.Errorf("parse %s: %w", file, err)
	}

	m := GoModule{Path: path.Dir(file)}
	if f.Module != nil {
		m.Module = f.Module.Mod.Path
	}

	if f.Go != nil {
		m.GoVersion = f.Go.Version
	}

	for _, r := range f.Require {
		m.Requires = append(m.Requires, r.Mod.Path)
	}

	return m, nil
}

// Each runs fn in every module at once and reports every failure, each prefixed
// with its module, not just the first.
//
// It does not bound the fan-out itself: the engine runs at most as many
// containers at once as it has CPUs (--oci-max-parallelism num-cpu) and queues
// the rest, a bound that holds across every check of a run. A bound here as
// well would leave CPUs idle while a check walks the modules a few at a time.
func Each(ctx context.Context, mods []GoModule, fn func(context.Context, GoModule) error) error {
	_, err := runEach(ctx, mods, func(ctx context.Context, m GoModule) (struct{}, error) {
		return struct{}{}, fn(ctx, m)
	})

	return err
}

// EachChange computes fn's diff in every module at once, and returns them
// merged onto src, or every failure: fn's own, or its diff's.
func EachChange(
	ctx context.Context, src *core.Directory, mods []GoModule,
	fn func(context.Context, GoModule) (*core.Changeset, error),
) (*core.Changeset, error) {
	results, err := runEach(ctx, mods, func(ctx context.Context, m GoModule) (*core.Changeset, error) {
		changes, err := fn(ctx, m)
		if err != nil {
			return nil, err
		}
		// Sync evaluates the diff now, so a module's failure is reported
		// as that module's.
		return changes.Sync(ctx)
	})
	if err != nil {
		return nil, err
	}

	return src.Changes(src).WithChangesets(results), nil
}

// runEach runs fn in every module at once, and returns the results in module
// order, or every failure sorted.
func runEach[T any](
	ctx context.Context, mods []GoModule, fn func(context.Context, GoModule) (T, error),
) ([]T, error) {
	var (
		mu      sync.Mutex
		errs    []error
		wg      sync.WaitGroup
		results = make([]T, len(mods))
	)
	for i, m := range mods {
		wg.Go(func() {
			result, err := fn(ctx, m)
			if err != nil {
				mu.Lock()

				errs = append(errs, fmt.Errorf("%s: %w", m.Path, err))
				mu.Unlock()

				return
			}

			results[i] = result
		})
	}

	wg.Wait()

	if len(errs) > 0 {
		slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })

		return nil, errors.Join(errs...)
	}

	return results, nil
}

// vendorDirectory is the name Go gives a directory of vendored packages: go
// mod vendor writes one at a module's root, and go work use -r skips every
// directory of that name, so a go.mod inside one is never a module of its own.
const vendorDirectory = "vendor"

// vendored reports whether file lies in a vendor directory, whose go.mod Go
// never reads as a module of its own: go work use -r skips it, and go mod
// vendor writes none.
func vendored(file string) bool {
	return slices.Contains(strings.Split(path.Dir(file), "/"), vendorDirectory)
}
