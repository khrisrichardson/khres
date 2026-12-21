// Package main is a Dagger module that checks the workspace's Omni cluster
// templates with omnictl.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/outcome"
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
//
// It keeps a receipt, with omnictl at its pinned tag as the tool: what it
// examined is each template, and what it found is each template omnictl
// rejects, with what omnictl says of it.
// +check
func (*OmniValidate) Templates(ctx context.Context, ws *dagger.Workspace) error {
	pinned, err := omnictl.New().Pinned(ctx)
	run := outcome.NewRun("omnictl", pinned)

	var src *core.Directory
	if err == nil {
		src, err = directory.Resolved(ctx, ws, templatesFiles)
	}

	if err == nil {
		err = templates(ctx, run, src)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// templates validates each template of src with omnictl, and fills run with
// them and each omnictl rejects.
func templates(ctx context.Context, run *sarif.Run, src *core.Directory) error {
	paths, err := attributesdirectory.AuthoredYAML(ctx, src)
	if err != nil {
		return err
	}

	found, err := template.Find(ctx, src, paths)
	if err != nil {
		return err
	}

	tool := omnictl.New(omnictl.OmnictlOpts{Source: src})
	examined := make([]string, 0, len(found))

	var rejected []rejection

	for _, t := range found {
		examined = append(examined, t.Path)

		said, rejects, validateErr := validate(ctx, tool, t.Path)
		if validateErr != nil {
			return fmt.Errorf("%s: %w", t.Path, validateErr)
		}

		if rejects {
			rejected = append(rejected, rejection{t.Path, said})
		}
	}

	judge(run, examined, rejected)

	return nil
}

// validate runs omnictl cluster template validate on the template at path and
// returns its verdict.
func validate(
	ctx context.Context, tool *omnictl.Omnictl, path string,
) (said string, rejects bool, err error) {
	command := tool.Cluster().TemplateValidate().WithExec([]string{"--file", path})

	verb, err := command.Verb(ctx)
	if err != nil {
		return "", false, err
	}

	args, err := command.Args(ctx)
	if err != nil {
		return "", false, err
	}

	ran := tool.Ctr().WithExec(append([]string{verb}, args...),
		core.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny})

	code, err := ran.ExitCode(ctx)
	if err != nil {
		return "", false, err
	}

	stderr, err := ran.Stderr(ctx)
	if err != nil {
		return "", false, err
	}

	return verdict(code, stderr)
}
