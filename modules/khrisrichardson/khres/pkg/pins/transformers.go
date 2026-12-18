// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/layout"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
)

// Transformers stands, among the patterns a declaration.Files reads, for what
// the workspace's pin transformers are built from: the Go packages of each
// toolchain with a Transformer API and a KRM function, and of the directories
// its go.mod replaces, with what they embed.
const Transformers = "khres:pin-transformers"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Transformers,
		From:     slices.Concat(krmfunction.Inputs, []string{declaration.Config}),
		Within: []string{
			layout.Dir(declaration.GoSources),
			layout.Dir(declaration.GoMods),
		},
		Find: transformerFiles,
	})
}

// transformerFiles returns the patterns of what the pin transformers of
// source are built from: the Go packages of each toolchain with a Transformer API and
// a KRM function, and of each directory its go.mod replaces, with what they
// embed. Go reads only the replaces of the module it builds, so those of the
// directories it replaces add nothing.
func transformerFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	apis, err := source.Glob(ctx, layout.Dir("*/*/"+krmfunction.API+"/"))
	if err != nil {
		return nil, fmt.Errorf("find Transformer APIs: %w", err)
	}

	var built []string

	for _, api := range apis {
		root := strings.TrimSuffix(path.Clean(api), "/"+krmfunction.API)

		dirs, builtErr := builtWith(ctx, source, root)
		if builtErr != nil {
			return nil, builtErr
		}

		built = append(built, dirs...)
	}

	embedded, err := gomodule.Embedded(ctx, source)
	if err != nil {
		return nil, err
	}

	goLayout, err := workspace.GoLayoutOf(ctx, source)
	if err != nil {
		return nil, err
	}

	slices.Sort(built)

	return workspace.GoPackagesBelow(slices.Compact(built), embedded, goLayout), nil
}

// builtWith returns root and the directories its go.mod replaces, when the
// toolchain at root has a KRM function and so is a pin transformer, and
// nothing when it has none.
func builtWith(ctx context.Context, source tree.Tree, root string) ([]string, error) {
	ok, err := source.Exists(ctx, path.Join(root, krmfunction.Function, "main.go"))
	if err != nil || !ok {
		return nil, err
	}

	file := path.Join(root, "go.mod")

	contents, err := source.Contents(ctx, file)
	if err != nil {
		return nil, err
	}

	replaced, err := workspace.LocalReplaces(file, contents)
	if err != nil {
		return nil, err
	}

	return append([]string{root}, replaced...), nil
}
