// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestCheckSetters(t *testing.T) {
	const releases = "https://github.com/example/tool/releases"

	tests := map[string]string{
		"KEY: x # kpt-set: ${" + tool + "}":                        "",
		"KEY: x # kpt-set: ${" + tool + ":tag}":                    "",
		"KEY: x # kpt-set: ${https://github.com/example/tool.git}": "",
		"KEY: x # kpt-set: ${" + releases + "}":                    "does not read",
		"KEY: x # kpt-set: ${" + releases + "/tag/" + v100 + "}":   "does not read",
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
	const gosec = "https://github.com/securego/gosec/releases/latest/download/" +
		"gosec_*_linux_amd64.tar.gz"
	for setter, want := range map[string]string{
		"${" + tool + "}":        tool,
		"${" + tool + "@digest}": tool,
		"${" + tool + "?asset}":  tool,
		"${" + gosec + "}":       gosec,
	} {
		m := releaseSignature.FindStringSubmatch(setter)
		if len(m) != 2 || m[1] != want {
			t.Errorf("releaseSignature on %q = %q, want %q", setter, m, want)
		}
	}
}
