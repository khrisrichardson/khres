// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package doc

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer,
		"a", "dagger/good-module", "dagger/header-first", "dagger/no-header",
		"dagger/elsewhere")
}
