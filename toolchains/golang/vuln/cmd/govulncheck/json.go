// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/toolchains/golang/vuln/pkg/vulnjson"

	"dagger.io/dagger/core"

	"dagger/govulncheck/internal/dagger"
)

// formatJSON is the output format JSON asks govulncheck for.
const formatJSON = "json"

// JSON runs govulncheck with the configured arguments and returns its report as a
// stream of JSON messages. Unlike Run, it does not fail on a finding, which the
// report itself carries, so a caller can read every finding, as Upgrades does
// to find what a fix exists for.
func (m *Govulncheck) JSON(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(append([]string{"-format", formatJSON}, m.Args...), dagger.ContainerWithExecOpts{
			UseEntrypoint: true,
			Expect:        core.ReturnTypeAny,
		}).
		Stdout(ctx)
}

// Upgrades runs govulncheck as JSON does and returns the go get arguments that
// move each dependency whose vulnerable function the code reaches to its newest
// fixed version, such as golang.org/x/net@v0.38.0. The standard library and the
// toolchain move with the Go version, so they are not among them.
func (m *Govulncheck) Upgrades(ctx context.Context) ([]string, error) {
	report, err := m.JSON(ctx)
	if err != nil {
		return nil, err
	}
	return upgrades(report)
}

// upgrades returns the go get arguments Upgrades returns for report, a stream
// of govulncheck JSON messages.
func upgrades(report string) ([]string, error) {
	found, err := vulnjson.Findings(strings.NewReader(report))
	if err != nil {
		return nil, err
	}
	newest := map[string]string{}
	for _, f := range found {
		if f.FixedVersion == "" || !f.Reached() {
			continue
		}
		top := f.Trace[0]
		if top.Module == "stdlib" || top.Module == "toolchain" {
			continue
		}
		if v, ok := newest[top.Module]; !ok || semver.Compare(f.FixedVersion, v) > 0 {
			newest[top.Module] = f.FixedVersion
		}
	}
	args := make([]string, 0, len(newest))
	for module, version := range newest {
		args = append(args, module+"@"+version)
	}
	slices.Sort(args)
	return args, nil
}
