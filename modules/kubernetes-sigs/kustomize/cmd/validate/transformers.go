// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/fn/runtime/runtimeutil"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/document"

	"dagger/kustomize-validate/internal/dagger"
)

// transformersFiles is what Transformers reads: the YAML files, and the
// .krmignore that says which of them the pin transformers leave alone.
var transformersFiles = declaration.Files{Inputs: pins.Patterns}

// transformerKind is the kind of a pin transformer's config, kustomize's term
// for a function in a transformers list.
const transformerKind = "Transformer"

// Transformers fails when a Transformer the pin transformers read declares a KRM function.
//
// A function is declared as kustomize reads one, from the resource's
// config.kubernetes.io/function annotation or its legacy forms.
//
// A pin transformer finds its Transformers by apiVersion and kind, and runs as
// the binary it is built to, so it never reads the annotation. kustomize does:
// kustomize fn run, with no function named, and kustomize build run them as the
// annotation says, from wherever it says, which is not where the workspace's
// own build puts the binary. A Transformer .krmignore leaves out, such as an
// example meant for kustomize, is not the pin transformers' and may declare one.
// +check
func (*KustomizeValidate) Transformers(ctx context.Context, ws *dagger.Workspace) error {
	source := treedirectory.Tree{Directory: transformersFiles.Source(ws)}

	declaring, err := declaringFunctions(ctx, source)
	if err != nil {
		return err
	}

	if len(declaring) > 0 {
		return fmt.Errorf("these Transformers declare a KRM function, which no pin "+
			"transformer reads; drop the annotation:\n%s", strings.Join(declaring, "\n"))
	}

	return nil
}

// declaringFunctions returns, as file: name, each Transformer of source that
// declares a KRM function, as kustomize's runtimeutil.GetFunctionSpec reads one,
// in file order. The Transformers are those document.Resources finds: by kind,
// wherever source keeps them, but those its .krmignore leaves out.
func declaringFunctions(ctx context.Context, source tree.Tree) ([]string, error) {
	found, err := document.Resources(ctx, source, "", transformerKind)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, r := range found {
		spec, err := runtimeutil.GetFunctionSpec(r.Node)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", r.File, r.Node.GetName(), err)
		}

		if spec != nil {
			out = append(out, r.File+": "+r.Node.GetName())
		}
	}

	return out, nil
}
