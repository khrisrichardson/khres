// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kind_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/dagger/kind"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), kind.Analyzer,
		"dagger/gofumpt", "dagger/kustomize", "dagger/markdownlint", "dagger/npm",
		"dagger/importvet-validate", "dagger/talos-transform", "dagger/kustomize-transform",
		"dagger/shellcheck", "dagger/taplo", "dagger/dex", "dagger/registry", "dagger/reads-transform")
}
