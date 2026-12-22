// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"context"
	"path"
	"slices"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
)

// Transformers stands, among the patterns a declaration.Files reads, for what
// the workspace's KRM functions are built from: the Go packages of each one
// krmfunction.Find finds, and of the directories its go.mod replaces, with
// what they embed. "Transformer" is kustomize's term for a function in a
// transformers list. Which functions move pins only running them says, as
// their Claims do, and a static read cannot run them, so it stands for every
// KRM function's sources: a deliberate superset of the pin transformers'.
const Transformers = "pins:transformers"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Transformers,
		From:     slices.Concat(krmfunction.Inputs, []string{declaration.Config}),
		Find:     transformerFiles,
	})
}

// transformerFiles returns the patterns of what the KRM functions of source
// are built from: the Go packages of each KRM function's module, and
// of each directory its go.mod replaces, with what they embed. Go reads only
// the replaces of the module it builds, so those of the directories it
// replaces add nothing.
func transformerFiles(ctx context.Context, source tree.Tree) ([]string, error) {
	functions, err := krmfunction.Find(ctx, source)
	if err != nil {
		return nil, err
	}

	built, err := modulesOf(ctx, source, functions)
	if err != nil {
		return nil, err
	}

	embedded, err := gomodule.Embedded(ctx, source)
	if err != nil {
		return nil, err
	}

	goLayout, err := gomodule.GoLayoutOf(ctx, source)
	if err != nil {
		return nil, err
	}

	slices.Sort(built)

	return gomodule.GoPackagesBelow(slices.Compact(built), embedded, goLayout), nil
}

// modulesOf returns the directory of each function's module and of each
// directory of source that its go.mod replaces.
func modulesOf(
	ctx context.Context, source tree.Tree, functions []krmfunction.Function,
) ([]string, error) {
	var modules []string

	for i := range functions {
		file := path.Join(functions[i].Module, "go.mod")

		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, err
		}

		replaced, err := gomodule.LocalReplaces(file, contents)
		if err != nil {
			return nil, err
		}

		modules = append(modules, functions[i].Module)
		modules = append(modules, replaced...)
	}

	return modules, nil
}
