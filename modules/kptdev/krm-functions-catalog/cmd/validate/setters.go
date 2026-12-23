// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/krm-functions-catalog-validate/internal/dagger"
)

// settersFiles is what Setters reads: the pins, and .gitattributes, which says
// which files are generated.
var settersFiles = declaration.Files{
	Inputs: []string{khrespins.Files, declaration.Attributes},
}

// Setters fails when a kpt-set setter names neither its source nor a file.
//
// A setter names where its value comes from: a URL, such as
// ${https://github.com/siderolabs/talos.git}; an image repository, such as
// ${registry.k8s.io/kube-apiserver}; or a file of the workspace, such as
// ${dagger.toml@digest}. An explicit Transformer is named the same way, by the
// source it reads, and a second policy for one source adds a qualifier, as
// ${https://github.com/siderolabs/talos.git?next} does. So any setter says what
// it pins without a search for the Transformer behind it, and no bare word can
// be read as either a Transformer or a file.
// Its receipt examines each hand-written file holding a pin, and finds each
// setter that names neither.
// +check
func (*KrmFunctionsCatalogValidate) Setters(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "krm-functions-catalog-validate setters", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, settersFiles)
		if err != nil {
			return err
		}

		pins, err := authoredPins(ctx, src)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, pinFiles(pins)...)
		judge(run, "setter-names-no-source", unnamed(pins))

		return nil
	})
}

// unnamed returns each pin whose setter names neither its source nor a file,
// with its key and setter.
func unnamed(pins []khrespins.Pin) []finding {
	var wrong []finding

	for _, p := range pins {
		if khrespins.NamesSource(p.Setter) {
			continue
		}

		if _, ok := khrespins.SetterFile(p.Setter); ok {
			continue
		}

		wrong = append(wrong, finding{file: p.File, message: fmt.Sprintf(
			"%s: ${%s} names no source or file; name the source by its URL", p.Key, p.Setter)})
	}

	return wrong
}

// authoredPins returns the pins of the files of src that no generator writes:
// a generated file's pins follow the files it is generated from.
func authoredPins(ctx context.Context, src *core.Directory) ([]khrespins.Pin, error) {
	src, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return nil, err
	}

	return khrespins.Read(ctx, treedirectory.Tree{Directory: src})
}
