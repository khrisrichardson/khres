// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tools

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"golang.org/x/mod/modfile"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/generate/toolchain"
)

// sdkModule is the module path of the Dagger Go SDK.
const sdkModule = "dagger.io/dagger"

// SDKOf returns the go directive and dagger.io/dagger version of mod, a go.mod.
func SDKOf(mod string) (SDK, error) {
	f, err := modfile.ParseLax(goModFile, []byte(mod), nil)
	if err != nil {
		return SDK{}, fmt.Errorf("parse go.mod: %w", err)
	}

	if f.Go == nil {
		return SDK{}, errors.New("go.mod has no go directive")
	}

	for _, req := range f.Require {
		if req.Mod.Path == sdkModule {
			return SDK{Go: f.Go.Version, Version: req.Mod.Version}, nil
		}
	}

	return SDK{}, errors.New("go.mod does not require " + sdkModule)
}

// tidying returns the Tidy that runs Go in place, over what edited returns.
//
// Go tidies outside any go.work, as Dagger builds the module, with the repository's
// modules its go.mod replaces with a directory there. It tolerates the SDK packages
// the module's generated code adds later. The replaces are written from what the
// go.mod requires before tidying, and again after.
func tidying(place checks.Place, edited Edited) Tidy {
	if edited == nil {
		edited = func(_ context.Context, edits tree.Edits) (fs.FS, error) {
			from, ok := place.Tree.(tree.FS)
			if !ok {
				return nil, fmt.Errorf("a %T gives no files to run Go over", place.Tree)
			}

			with, err := edits.Diff(from.FS)

			return with.To, err
		}
	}

	return func(ctx context.Context, edits tree.Edits, dir, mod string) (tree.Edits, error) {
		mods, err := gomodule.GoModContentsIn(ctx, place.Tree)
		if err != nil {
			return nil, err
		}

		if mod, err = gomodule.WithReplacesFor(mods, dir, mod); err != nil {
			return nil, err
		}

		manifest, sums := path.Join(dir, goModFile), path.Join(dir, goSumFile)

		source, err := edited(ctx, append(slices.Clone(edits), tree.Write(manifest, mod)))
		if err != nil {
			return nil, err
		}

		tidied, err := place.Runner.Run(ctx, toolchain.Request(source, dir, "mod", "tidy", "-e"))
		if err != nil {
			return nil, fmt.Errorf("tidy %s: %w", dir, err)
		}

		var out tree.Edits

		for _, edit := range tidied.Edits {
			switch edit.Path {
			case manifest:
				mod = edit.Contents
			case sums:
				out = append(out, edit)
			}
		}

		if mod, err = gomodule.WithReplacesFor(mods, dir, mod); err != nil {
			return nil, err
		}

		return append(out, tree.Write(manifest, mod)), nil
	}
}
