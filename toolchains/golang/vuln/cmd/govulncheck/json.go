// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"dagger/govulncheck/internal/dagger"
)

// formatJSON is the output format JSON asks govulncheck for.
const formatJSON = "json"

// JSON runs govulncheck with the configured arguments and returns its report as a
// stream of JSON messages. Unlike Run, it does not fail on a finding, which the
// report itself carries, so a caller can read every finding.
func (m *Govulncheck) JSON(ctx context.Context) (string, error) {
	return m.Ctr.
		WithExec(append([]string{"-format", formatJSON}, m.Args...), dagger.ContainerWithExecOpts{
			UseEntrypoint: true,
			Expect:        core.ReturnTypeAny,
		}).
		Stdout(ctx)
}
