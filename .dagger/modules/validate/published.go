// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/secret"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/cosign"
	"dagger/validate/internal/dagger/clients/kustomize"
	"dagger/validate/registry"
)

// publishedFiles is what Published reads: what the KRM functions' images are built from.
var publishedFiles = declaration.Files{Inputs: []string{pins.Transformers}}

// The rule of each of Published's findings, and the tag it publishes, one a release has.
const (
	rulePublished = "published-again"
	publishedTag  = "v0.0.1"
)

// Published fails when a KRM function's image cannot be published with the pinned tools.
//
// A release publishes the images on main, after the change that broke it has landed. So
// this publishes one, as a release does, to a registry that lasts as long as the check,
// signed with a key made for it: it writes the image's SBOM, CBOM and VEX, signs the
// image, and attests each. Then it publishes the image again, which must verify what the
// first did and push nothing. A flag one of the tools no longer has fails it.
//
// Nothing leaves the engine: the key signs with no certificate and in no transparency
// log. So it says nothing of keyless signing, which needs a token only a workflow has.
//
// Its receipt examines the function that published, by its DAG link, and finds what a
// second publish pushed.
//
// +check
//
//nolint:daggercontrol // it finds what the pinned tools push, whatever the workspace holds
func (*Validate) Published(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "validate published", func(run *sarif.Run) (err error) {
		source, err := directory.Resolved(ctx, ws, publishedFiles)
		if err != nil {
			return err
		}

		functions, err := kustomize.New().Functions(ctx, source)
		if err != nil {
			return err
		}

		if len(functions) == 0 {
			return errNoFunctions
		}

		host, err := registry.Host()
		if err != nil {
			return err
		}

		to, err := registry.Serve(ctx, host)
		if err != nil {
			return err
		}

		defer func() { err = errors.Join(err, to.Close()) }()

		key, err := throwawayKey(ctx)
		if err != nil {
			return err
		}

		var pushed [2]int

		for i := range pushed {
			_, err := functions[0].Publish(ctx, to.Address+"/published:"+publishedTag,
				kustomize.KustomizeKrmFunctionPublishOpts{SigningKey: key})
			if err != nil {
				return fmt.Errorf("publish, time %d: %w", i+1, err)
			}

			pushed[i] = len(to.Pushed())
		}

		outcome.Reported(run, outcome.KindDaggerFunction, link("KustomizeKrmFunction", "publish"))
		judge(run, publishedFindings(to.Pushed(), pushed[0]))

		return nil
	})
}

// throwawayKey returns a new cosign key with no password, for no image that anyone uses.
func throwawayKey(ctx context.Context) (*dagger.Secret, error) {
	const dir, file = "/key", "cosign.key"

	key, err := cosign.New().Ctr().
		WithWorkdir(dir).
		WithEnvVariable("COSIGN_PASSWORD", "").
		WithExec([]string{"generate-key-pair"}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		File(dir + "/" + file).
		Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("make a key: %w", err)
	}

	return secret.New("published-key", []byte(key), key), nil
}

// publishedFindings returns a finding when a second publish pushed any of pushed, the
// manifests of both, of which the first pushed the first ones.
func publishedFindings(pushed []string, first int) []checks.Finding {
	again := pushed[first:]
	if len(again) == 0 {
		return nil
	}

	return []checks.Finding{{
		URI: link("KustomizeKrmFunction", "publish"), Rule: rulePublished,
		Message: "publishing the same image again pushed " + strings.Join(again, ", ") +
			": it did not find the signature and the attestations that the first publish made",
	}}
}
