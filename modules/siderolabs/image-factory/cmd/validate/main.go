// Package main is a Dagger module that checks the Image Factory starts and
// stores a schematic, with its registry.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/image-factory-validate/internal/dagger/clients/wolfi"

	imagefactory "dagger/image-factory-validate/internal/dagger/clients/image-factory"
)

const (
	// defaultSchematic is the ID of the schematic with no customizations,
	// one of the well-known IDs the factory's API documentation lists.
	defaultSchematic = "376567988ad370138ad8b2698212367b8edcb69b5fd68c80be1f2ec7d603b4ba"
	// answerFile is where curl writes the factory's answer.
	answerFile = "/tmp/answer.json"
)

// ImageFactoryValidate checks the image-factory module's service.
type ImageFactoryValidate struct{}

// Schematic fails when the factory does not start and store a schematic.
//
// It posts the schematic with no customizations and expects the ID Sidero
// documents for it, which the factory returns only after writing the schematic
// to its registry.
//
// It keeps a receipt, named for the check and versioned by this module's own
// source, since its judgement of the factory's answer is this module's own
// code: what it examined is the factory's service, by its DAG link, and what
// it found is a factory that does not answer, refuses the schematic, or
// answers with another ID. A curl that cannot run is why it could not run.
//
// +check
func (*ImageFactoryValidate) Schematic(ctx context.Context) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("image-factory-validate schematic", version)

	if err == nil {
		err = schematic(ctx, run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// schematic posts the schematic with no customizations to a factory, and fills
// run with its service and what its answer shows.
func schematic(ctx context.Context, run *sarif.Run) error {
	factory := imagefactory.New()

	host, err := factory.Host(ctx)
	if err != nil {
		return err
	}

	url, err := factory.URL(ctx)
	if err != nil {
		return err
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: []string{"curl"}}).
		WithServiceBinding(host, factory.Service()).
		WithExec([]string{
			"curl", "--fail-with-body", "--silent", "--show-error",
			"--retry", "5", "--retry-all-errors",
			// A factory that accepts the request and never answers fails the
			// check, rather than leaving it waiting.
			"--max-time", "300",
			// To a file, which curl empties before each retry, so it holds
			// the last answer alone.
			"--output", answerFile,
			"--data-binary", "customization: {}\n",
			url + "/schematics",
		}, core.ContainerWithExecOpts{Expect: core.ReturnTypeAny})

	code, err := ctr.ExitCode(ctx)
	if err != nil {
		return err
	}

	stderr, err := ctr.Stderr(ctx)
	if err != nil {
		return err
	}

	// The factory's answer, when it gave one: curl --fail-with-body writes
	// it even when the factory answers with an error.
	answer, _ := ctr.File(answerFile).Contents(ctx)

	found, err := posted(code, stderr, answer)
	if err != nil {
		return err
	}

	judge(run, found)

	return nil
}
