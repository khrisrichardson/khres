// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/exp-validate/internal/dagger/clients/apidiff"
)

// change is an incompatible change of a module's exported API.
type change struct {
	// module is the module's path.
	module string
	// message is what changed, as apidiff says it.
	message string
}

// String describes c, for the check's report.
func (c change) String() string { return c.module + ": " + c.message }

// removed is the change of a module that is gone, or whose every package is.
const removed = "removed"

// breaks returns the incompatible changes of libraries, module paths of was,
// the newest release's state, to parent, that of HEAD's parent, and to is,
// HEAD's. It loads only the libraries whose files parent and is do not share:
// what the two share, HEAD did not break.
func breaks(
	ctx context.Context, libraries []string, was, parent, is *state,
) (before, now []change, err error) {
	type pair struct{ before, now []change }

	found := make([]pair, len(libraries))
	errs := make([]error, len(libraries))

	var wg sync.WaitGroup
	for i, module := range libraries {
		wg.Go(func() {
			found[i].before, found[i].now, errs[i] = moduleBreaks(ctx, module, was, parent, is)
			if errs[i] != nil {
				errs[i] = fmt.Errorf("%s: %w", module, declaration.Explain(errs[i]))
			}
		})
	}

	wg.Wait()

	for _, p := range found {
		before = append(before, p.before...)
		now = append(now, p.now...)
	}

	return before, now, errors.Join(errs...)
}

// moduleBreaks returns what breaks does, for one module.
func moduleBreaks(
	ctx context.Context, module string, was, parent, is *state,
) (before, now []change, err error) {
	then, err := parent.digest(ctx, module)
	if err != nil {
		return nil, nil, err
	}

	head, err := is.digest(ctx, module)
	if err != nil || head == then {
		return nil, nil, err
	}

	base, err := was.export(ctx, module)
	if err != nil || base == nil {
		return nil, nil, err
	}

	if before, err = incompatible(ctx, module, base, parent); err != nil {
		return nil, nil, fmt.Errorf("HEAD's parent: %w", err)
	}

	now, err = incompatible(ctx, module, base, is)

	return before, now, err
}

// incompatible returns the incompatible changes of module from base, its export
// data at the newest release, to s.
func incompatible(
	ctx context.Context, module string, base *core.File, s *state,
) ([]change, error) {
	export, err := s.export(ctx, module)
	if err != nil {
		return nil, err
	}

	if export == nil {
		return []change{{module: module, message: removed}}, nil
	}

	const was, is = "/tmp/was.export", "/tmp/is.export"

	printed, err := apidiff.New().Ctr().
		WithMountedFile(was, base).
		WithMountedFile(is, export).
		WithExec([]string{binary, "-m", "-incompatible", was, is}).
		Stdout(ctx)
	if err != nil {
		return nil, err
	}

	return changes(module, printed)
}

// changes returns the changes of module that apidiff printed, one a line, each
// after a dash. It fails on a line of any other form, which would otherwise be
// a change nobody reads.
func changes(module, printed string) ([]change, error) {
	var out []change

	for line := range strings.Lines(printed) {
		message, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !ok {
			return nil, fmt.Errorf("apidiff printed %q: want a change after a dash", line)
		}

		out = append(out, change{module: module, message: message})
	}

	return slices.Clip(out), nil
}
