// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package formatter finds the files a formatter's generator formats, and fails
// when there are none, so that its stale check never passes on files nothing
// read.
//
// It rests on the engine's reading of .gitattributes, on the outcome package,
// and on the identity of the Dagger module that calls it.
package formatter

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// A Generator is the generator that formats, by its own name in the module that
// calls this package, as dagger.toml names it: such as format.
type Generator string

// Authored returns the files of source that match any of patterns and that no
// generator writes, which are the ones g formats, each once and in the order
// of patterns. It fails, as FoundNo says, when there are none; what names one
// of them, such as "hand-written Go file".
func (g Generator) Authored(
	ctx context.Context, source *core.Directory, what string, patterns ...string,
) ([]string, error) {
	var out []string

	for _, pattern := range patterns {
		files, err := directory.Authored(ctx, source, pattern)
		if err != nil {
			return nil, err
		}

		for _, file := range files {
			if !slices.Contains(out, file) {
				out = append(out, file)
			}
		}
	}

	if len(out) == 0 {
		return nil, g.FoundNo(ctx, what)
	}

	return out, nil
}

// FoundNo returns the error of g when it found no what to format: it could not
// run. Its search may be broken, and a stale check that passed would say that
// files nothing read are formatted.
func (g Generator) FoundNo(ctx context.Context, what string) error {
	// The name the workspace registers the module by, whatever the module's own.
	name, nameErr := core.NewCurrentModule().Name(ctx)
	version, versionErr := module.Version(ctx)

	if err := errors.Join(nameErr, versionErr); err != nil {
		return errors.Join(g.advice(name, what), err)
	}

	run := outcome.NewRun(name+" "+string(g), version)
	outcome.Failed(run, g.advice(name, what))

	return outcome.Err(run)
}

// advice says that g, a generator of the module dagger.toml names owner, found
// no what, and what to do about it.
func (g Generator) advice(owner, what string) error {
	return fmt.Errorf("found no %s: mend the search, or, when the workspace holds none, "+
		"add %s to generate.skip of %s in dagger.toml", what, g, owner)
}
