// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"unicode"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// Hold holds the generator that defers it to f, the Files it declares: when
// the generator returns a changeset and no error, Hold replaces them with an
// error unless every change is one the generator may make, as a reconcile
// checks it. A generator defers it with named results, so it refuses a change
// outside its declarations however it runs, under a reconcile or a plain
// dagger generate:
//
//	func (m *Grype) Bindings(
//		ctx context.Context, ws *dagger.Workspace,
//	) (cs *dagger.Changeset, err error) {
//		defer declared.Hold(ctx, bindingsFiles, &cs, &err)
//
// It knows the generator's declarations alone, not the others', so of a file
// the generator shares it holds it to the parts it owns, and leaves a
// normalizer's yielding to the others to the reconcile.
//
//nolint:gocritic // Hold replaces the deferring generator's error result, so it takes its address.
func Hold(ctx context.Context, f workspace.Files, cs **core.Changeset, err *error) {
	if *err != nil || *cs == nil {
		return
	}

	name, nerr := generatorName(ctx)
	if nerr != nil {
		*cs, *err = nil, nerr

		return
	}

	dir, derr := workspace.DaggerModuleDir(ctx)
	if derr != nil {
		*cs, *err = nil, derr

		return
	}

	own := ownership.Declarations{name: f.InDir(dir)}
	if cerr := own.Check(ctx, name, directory.Changes{Changeset: *cs}); cerr != nil {
		*cs, *err = nil, cerr
	}
}

// generatorName returns the name of the generator that deferred Hold, as
// Dagger names it, <module>/<function>: the calling module's name and the
// function's, in kebab case.
func generatorName(ctx context.Context) (string, error) {
	module, err := core.NewCurrentModule().Name(ctx)
	if err != nil {
		return "", fmt.Errorf("name the calling module: %w", err)
	}

	// Above generatorName are Hold and the generator that deferred it.
	function := "generator"

	pcs := make([]uintptr, 1)
	if runtime.Callers(3, pcs) == 1 {
		frame, _ := runtime.CallersFrames(pcs).Next()
		function = kebab(frame.Function[strings.LastIndex(frame.Function, ".")+1:])
	}

	return module + "/" + function, nil
}

// kebab returns name, a Go identifier, in Dagger's kebab case: Bindings is
// bindings, and KustomizeFormat is kustomize-format.
func kebab(name string) string {
	var b strings.Builder

	for i, r := range name {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('-')
			}

			r = unicode.ToLower(r)
		}

		b.WriteRune(r)
	}

	return b.String()
}
