// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package daggerdoc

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
		"a", "dagger/good-module", "dagger/header-first", "dagger/no-header",
		"dagger/elsewhere")
}
