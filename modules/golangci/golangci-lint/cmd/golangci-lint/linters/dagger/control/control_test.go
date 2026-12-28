// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer,
		"dagger/controlled", "dagger/partial", "elsewhere")
}
