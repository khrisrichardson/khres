// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// A setter in the documented form, with or without a suffix, is read; one that
// names CodeRabbit's release host in any other form fails, rather than being
// skipped.
func TestCheckSetters(t *testing.T) {
	tests := map[string]string{
		"KEY: x # kpt-set: ${" + cli + "}":                                    "",
		"KEY: x # kpt-set: ${" + cli + ":tag}":                                "",
		"KEY: x # kpt-set: ${https://github.com/example/tool.git}":            "",
		"KEY: x # kpt-set: ${https://cli.coderabbit.ai/install.sh}":           "does not read",
		"KEY: x # kpt-set: ${https://cli.coderabbit.ai/releases/0.9.9/x.zip}": "does not read",
	}
	for doc, want := range tests {
		err := NewKind().CheckSetters([]*yaml.RNode{yaml.MustParse(doc)})
		if want == "" && err != nil {
			t.Errorf("CheckSetters(%q) = %v, want nil", doc, err)
		}

		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("CheckSetters(%q) = %v, want an error about %q", doc, err, want)
		}
	}
}

func TestReleaseSignature(t *testing.T) {
	for setter, want := range map[string]string{
		"${" + cli + "}":        cli,
		"${" + cli + ":tag}":    cli,
		"${" + cli + "@digest}": cli,
	} {
		m := releaseSignature.FindStringSubmatch(setter)
		if len(m) != 2 || m[1] != want {
			t.Errorf("releaseSignature on %q = %q, want %q", setter, m, want)
		}
	}
}
