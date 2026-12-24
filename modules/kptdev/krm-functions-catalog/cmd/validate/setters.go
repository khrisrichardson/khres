// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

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

// transformerKind is the kind of every explicit Transformer, whatever its API,
// each named by the setter it pins.
const transformerKind = "Transformer"

// settersFiles is what Setters reads: the YAML a pin or an explicit Transformer
// may be in, and .gitattributes, which says which files are generated.
var settersFiles = declaration.Files{
	Inputs: slices.Concat(khrespins.Patterns, []string{declaration.AttributesFiles}),
}

// Setters fails when a kpt-set setter names no source, file or known policy.
//
// A setter names where its value comes from: a URL, such as
// ${https://github.com/siderolabs/talos.git}; an image repository, such as
// ${registry.k8s.io/kube-apiserver}; or a file of the workspace, such as
// ${dagger.toml@digest}. An explicit Transformer is named the same way, by the
// source it reads, and a second policy for one source adds a qualifier, as
// ${https://github.com/siderolabs/talos.git?next} does. So any setter says what
// it pins without a search for the Transformer behind it, and no bare word can
// be read as either a Transformer or a file.
//
// A qualifier that no explicit Transformer is named by fails too. No pin
// transformer writes such a setter, or says so: a misspelled policy would leave
// its pin at one version for good.
//
// Its receipt examines each hand-written file holding a pin, and finds each
// setter that breaks this.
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

		transformers, err := khrespins.Resources(
			ctx, treedirectory.Tree{Directory: src}, "", transformerKind)
		if err != nil {
			return err
		}

		defined := map[string]bool{}
		for _, t := range transformers {
			defined[t.Node.GetName()] = true
		}

		outcome.Reported(run, outcome.KindFile, pinFiles(pins)...)
		judge(run, "setter-names-no-source", unnamed(pins))
		judge(run, "setter-names-no-policy", undefined(pins, defined))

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

// undefined returns each pin whose setter follows a policy that defined, the
// name of each explicit Transformer, does not hold. A source SourceOf cannot
// read has no policy to look up.
func undefined(pins []khrespins.Pin, defined map[string]bool) []finding {
	var wrong []finding

	for _, p := range pins {
		source, err := khrespins.SourceOf(p.Setter)
		if err != nil || source.Policy == "" {
			continue
		}

		// What follows the policy, as a commit's ?ref/hash/string does, selects a
		// part of the value the same Transformer pins.
		qualifier := "?" + source.Policy
		before, _, _ := strings.Cut(p.Setter, qualifier)

		if name := before + qualifier; !defined[name] {
			wrong = append(wrong, finding{file: p.File, message: fmt.Sprintf(
				"%s: ${%s} follows policy %q, but no Transformer is named %s",
				p.Key, p.Setter, source.Policy, name)})
		}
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
