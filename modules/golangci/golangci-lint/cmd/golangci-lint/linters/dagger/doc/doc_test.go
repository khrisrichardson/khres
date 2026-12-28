// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package doc_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/dagger/doc"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), doc.Analyzer,
		"a", "dagger/good-module", "dagger/header-first", "dagger/no-header",
		"dagger/elsewhere")
}
