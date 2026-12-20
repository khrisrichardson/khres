// Package main is a Dagger module that checks the workspace's Omni cluster
// templates with omnictl.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg/cluster/template"

	"dagger/omni-validate/internal/dagger"
	"dagger/omni-validate/internal/dagger/clients/omnictl"
)

// OmniValidate checks the workspace's Omni cluster templates with omnictl.
type OmniValidate struct{}

// templatesFiles is what Templates reads: the templates and the patches they
// name, and .gitattributes, which says which is generated.
var templatesFiles = declaration.Files{
	Inputs: []string{template.Files, declaration.Attributes},
}

// Templates fails when an Omni cluster template breaks Omni's rules.
//
// Its structure, its Talos and Kubernetes version formats, and every config
// patch it names, which must load as Talos configuration and must not set
// anything Omni manages itself, such as the install image or the cluster's
// secrets. omnictl validates offline; nothing talks to an Omni instance.
// +check
func (*OmniValidate) Templates(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, templatesFiles)
	if err != nil {
		return err
	}

	paths, err := attributesdirectory.AuthoredYAML(ctx, src)
	if err != nil {
		return err
	}

	templates, err := template.Find(ctx, src, paths)
	if err != nil {
		return err
	}

	var errs []error

	for _, t := range templates {
		_, err := omnictl.New(omnictl.OmnictlOpts{Source: src}).
			Cluster().
			TemplateValidate().
			WithExec([]string{"--file", t.Path}).
			Stdout(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", t.Path, declaration.Explain(err)))
		}
	}

	return errors.Join(errs...)
}
