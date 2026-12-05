// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package daggerkind

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	// GOFLAGS configures the build of this test binary (go-validate/test sets
	// -race -covermode=atomic). The packages analysistest loads inherit the
	// environment, and coverage instrumentation would add an import of
	// sync/atomic that the GOPATH-style testdata cannot resolve.
	t.Setenv("GOFLAGS", "")
	analysistest.Run(t, analysistest.TestData(), Analyzer,
		"dagger/gofumpt", "dagger/kustomize", "dagger/markdownlint", "dagger/npm",
		"dagger/importvet-validate", "dagger/talos-transform", "dagger/kustomize-transform",
		"dagger/shellcheck", "dagger/taplo", "dagger/dex", "dagger/registry", "dagger/reads-transform")
}
