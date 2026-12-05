// Package main is a Dagger module that checks the workspace's Go code and every
// prebuilt tool binary for known vulnerabilities with govulncheck.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/vuln-validate/internal/dagger"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// VulnValidate checks the workspace's Go modules for known vulnerabilities.
type VulnValidate struct{}

// Vulnerabilities fails when Go code reaches a known vulnerability.
//
// govulncheck reports only the vulnerabilities a module's code actually reaches.
// +check
// +cache="24h"
func (*VulnValidate) Vulnerabilities(ctx context.Context, ws *dagger.Workspace) error {
	src := workspace.Sources(ws)
	mods, err := workspace.GoModules(ctx, src)
	if err != nil {
		return err
	}
	return workspace.Each(ctx, mods, func(ctx context.Context, t workspace.GoModule) error {
		_, err := govulncheck.New(govulncheck.GovulncheckOpts{
			Source: src,
			Path:   t.Path,
		}).Run(ctx)
		return workspace.Explain(err)
	})
}
