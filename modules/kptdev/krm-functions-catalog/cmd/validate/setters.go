// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"

	"dagger/krm-functions-catalog-validate/internal/dagger"
)

// settersFiles is what Setters reads: the pins, and .gitattributes, which says
// which files are generated.
var settersFiles = workspace.Files{
	Inputs: []string{workspace.PinnedFiles, workspace.Attributes},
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
// +check
func (*KrmFunctionsCatalogValidate) Setters(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, settersFiles)
	if err != nil {
		return err
	}

	src, err = workspace.WithoutGenerated(ctx, src)
	if err != nil {
		return err
	}

	pins, err := workspace.Pins(ctx, src)
	if err != nil {
		return err
	}

	if wrong := unnamed(pins); len(wrong) > 0 {
		return fmt.Errorf("these setters name no source or file; name the source by its URL:\n%s",
			strings.Join(wrong, "\n"))
	}

	return nil
}

// unnamed returns where each pin is whose setter names neither its source nor a
// file, with the setter.
func unnamed(pins []workspace.Pin) []string {
	var wrong []string

	for _, p := range pins {
		if workspace.NamesSource(p.Setter) {
			continue
		}

		if _, ok := workspace.SetterFile(p.Setter); ok {
			continue
		}

		wrong = append(wrong, fmt.Sprintf("%s: %s: ${%s}", p.File, p.Key, p.Setter))
	}

	return wrong
}
