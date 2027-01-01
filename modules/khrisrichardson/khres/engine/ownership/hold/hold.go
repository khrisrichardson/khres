// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package hold holds a generator to what it declares it writes, as it runs: a
// generator defers Changes first, so it refuses a change outside its
// declarations however it runs, under a reconcile or a plain dagger generate.
package hold

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"unicode"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// Changes holds the generator that defers it to f, the Files it declares: when
// the generator returns a changeset and no error, Changes replaces them with an
// error unless every change is one the generator may make, as a reconcile
// checks it. A generator defers it with named results:
//
//	func (m *Grype) Bindings(
//		ctx context.Context, ws *dagger.Workspace,
//	) (cs *dagger.Changeset, err error) {
//		defer hold.Changes(ctx, bindingsFiles, &cs, &err)
//
// It knows the generator's declarations alone, not the others', so of a file
// the generator shares it holds it to the parts it owns, and leaves a
// normalizer's yielding to the others, and a floor's raising only what another
// owns, to the reconcile, by ownership's CheckOwn.
//
//nolint:gocritic // Changes replaces the deferring generator's error, so it takes its address.
func Changes(ctx context.Context, f declaration.Files, cs **core.Changeset, err *error) {
	if *err != nil || *cs == nil {
		return
	}

	name, nerr := generatorName(ctx)
	if nerr != nil {
		*cs, *err = nil, nerr

		return
	}

	dir, derr := declaration.DaggerModuleDir(ctx)
	if derr != nil {
		*cs, *err = nil, derr

		return
	}

	own := ownership.Declarations{name: model.Files(f.InDir(tree.Exactly(dir)))}
	if cerr := own.CheckOwn(ctx, name, directory.Changes{Changeset: *cs}); cerr != nil {
		*cs, *err = nil, cerr
	}
}

// generatorName returns the name of the generator that deferred Changes, as
// Dagger names it, <module>/<function>: the calling module's name and the
// function's, in kebab case.
func generatorName(ctx context.Context) (string, error) {
	module, err := core.NewCurrentModule().Name(ctx)
	if err != nil {
		return "", fmt.Errorf("name the calling module: %w", err)
	}

	// Above generatorName are Changes and the generator that deferred it.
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
