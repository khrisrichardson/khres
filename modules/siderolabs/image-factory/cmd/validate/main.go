// Package main is a Dagger module that checks the Image Factory starts and
// stores a schematic, with its registry.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"encoding/json"
	"fmt"

	"dagger.io/dagger/core"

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
// +check
func (*ImageFactoryValidate) Schematic(ctx context.Context) error {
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

	if code != 0 {
		stderr, stderrErr := ctr.Stderr(ctx)
		if stderrErr != nil {
			return stderrErr
		}
		// The factory's answer, when it gave one: curl --fail-with-body
		// writes it.
		answer, _ := ctr.File(answerFile).Contents(ctx)

		return fmt.Errorf("post the schematic: %s%s", stderr, answer)
	}

	answer, err := ctr.File(answerFile).Contents(ctx)
	if err != nil {
		return err
	}

	var resp struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(answer), &resp); err != nil {
		return fmt.Errorf("parse %q: %w", answer, err)
	}

	if resp.ID != defaultSchematic {
		return fmt.Errorf("schematic ID %q, want %q", resp.ID, defaultSchematic)
	}

	return nil
}
