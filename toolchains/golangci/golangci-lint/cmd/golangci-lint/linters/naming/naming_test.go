// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package naming

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	// The packages analysistest loads inherit GOFLAGS, and coverage
	// instrumentation would add an import the GOPATH-style testdata cannot
	// resolve; see daggerdoc's test.
	t.Setenv("GOFLAGS", "")
	analysistest.Run(t, analysistest.TestData(), Analyzer,
		"pintransformers", "encoding/json", "httptest", "kustomization", "util",
		"daggertoml", "long", "providertest", "selfsigned")
}

func TestTerms(t *testing.T) {
	t.Setenv("GOFLAGS", "")

	term := Term{Term: "selfsigned", Reason: "upstream: crypto/x509 names it so"}

	a, err := NewAnalyzer(Settings{Terms: []Term{term}})
	if err != nil {
		t.Fatal(err)
	}

	analysistest.Run(t, analysistest.TestData(), a, "allowed/selfsigned")
}

func TestTermReason(t *testing.T) {
	for _, reason := range []string{"", "because", "domain:", "domain: "} {
		if _, err := NewAnalyzer(Settings{Terms: []Term{{Term: "krm", Reason: reason}}}); err == nil {
			t.Errorf("NewAnalyzer(reason %q) = nil error, want one", reason)
		}
	}

	term := Term{Term: "krm", Reason: "initialism: Kubernetes Resource Model"}
	if _, err := NewAnalyzer(Settings{Terms: []Term{term}}); err != nil {
		t.Errorf("NewAnalyzer(initialism) = %v", err)
	}
}

func TestSplitWords(t *testing.T) {
	got := splitWords("HTTPServer pinTransformers self-signed v2Beta")
	want := []string{"HTTP", "Server", "pin", "Transformers", "self", "signed", "v", "Beta"}

	if len(got) != len(want) {
		t.Fatalf("splitWords = %q, want %q", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitWords = %q, want %q", got, want)
		}
	}
}
