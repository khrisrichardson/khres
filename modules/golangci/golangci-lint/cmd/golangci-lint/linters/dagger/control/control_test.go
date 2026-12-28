// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package control_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/dagger/control"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), control.Analyzer,
		"dagger/controlled", "dagger/partial", "elsewhere")
}
