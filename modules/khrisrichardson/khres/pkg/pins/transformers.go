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
//
// It is a collection too: each function is an item, keyed by its Go module's
// directory, that reads what that function alone is built from.
const Transformers = "pins:transformers"

// FunctionSources stands for the same files as Transformers, for what reads
// them beside what it examines, as a kustomization's build runs the functions
// the kustomization names. A workspace may hold kustomizations and no KRM
// function, so finding none is no refusal, which it is for a reader of
// Transformers, whose functions are what it examines.
const FunctionSources = "pins:function-sources"

// from are the patterns of the files finding the functions, and what each is
// built from, reads.
var from = slices.Concat(krmfunction.Inputs, []string{declaration.Config})

// within are the patterns of what a function may be built from, which finding what each
// is built from reads too.
var within = slices.Concat(from, gomodule.PackageFiles, gomodule.CompiledSources)

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: Transformers,
		From:     from,
		Within:   within,
		Items:    transformers,
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: FunctionSources,
		From:     from,
		Within:   within,
		Find:     functionSources,
		Optional: true,
	})
}

// functionSources returns the patterns of what the KRM functions of source are
// built from: what Transformers finds, so the two never disagree.
func functionSources(ctx context.Context, source tree.Tree) ([]string, error) {
	d, err := discovery.Collection(Transformers)
	if err != nil {
		return nil, err
	}

	return d.Find(ctx, source)
}

// transformers returns the KRM functions of source, each keyed by its Go
// module's directory, with the patterns of what it is built from: the Go
// packages of its module, and of each directory its go.mod replaces, with what
// they embed and are built from beside their Go files. Go reads only the
// replaces of the module it builds, so those of the directories it replaces add
// nothing.
func transformers(ctx context.Context, source tree.Tree) (map[string][]string, error) {
	functions, err := krmfunction.Find(ctx, source)
	if err != nil {
		return nil, err
	}

	beside, err := gomodule.Beside(ctx, source)
	if err != nil {
		return nil, err
	}

	goLayout, err := gomodule.GoLayoutOf(ctx, source)
	if err != nil {
		return nil, err
	}

	out := make(map[string][]string, len(functions))

	for i := range functions {
		built, err := modulesOf(ctx, source, functions[i].Module)
		if err != nil {
			return nil, err
		}

		out[functions[i].Module] = gomodule.GoPackagesBelow(built, beside, goLayout)
	}

	return out, nil
}

// modulesOf returns module, a directory of source that holds a Go module, and
// each directory of source that its go.mod replaces, sorted.
func modulesOf(ctx context.Context, source tree.Tree, module string) ([]string, error) {
	file := path.Join(module, "go.mod")

	contents, err := source.Contents(ctx, file)
	if err != nil {
		return nil, err
	}

	replaced, err := gomodule.LocalReplaces(file, contents)
	if err != nil {
		return nil, err
	}

	modules := append([]string{module}, replaced...)
	slices.Sort(modules)

	return slices.Compact(modules), nil
}
