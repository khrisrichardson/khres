// Package main is a Dagger module that checks the workspace's Go code, every
// prebuilt tool binary, and every pinned Wolfi package, crate and npm tool for
// known vulnerabilities, with govulncheck and through osv.dev.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/discover"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/vuln-validate/internal/dagger"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// VulnValidate checks the workspace's Go modules for known vulnerabilities.
type VulnValidate struct{}

// vulnerabilitiesFiles is what Vulnerabilities reads: the Go packages, and the
// vulnerability database, which changes with no change here.
var vulnerabilitiesFiles = workspace.Files{Reads: workspace.GoPackages, Network: true}

// Vulnerabilities fails when Go code reaches a known vulnerability.
//
// govulncheck reports only the vulnerabilities a module's code actually reaches.
// +check
// +cache="24h"
func (*VulnValidate) Vulnerabilities(ctx context.Context, ws *dagger.Workspace) error {
	src, err := discover.Resolved(ctx, ws, vulnerabilitiesFiles)
	if err != nil {
		return err
	}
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
