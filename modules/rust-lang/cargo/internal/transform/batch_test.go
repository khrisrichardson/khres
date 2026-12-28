// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/transform"
)

func TestCheckSetters(t *testing.T) {
	tests := []struct {
		line string
		ok   bool
	}{
		{`A: 0.10.0 # kpt-set: ${https://crates.io/crates/taplo-cli}`, true},
		{`A: "0" # kpt-set: ${https://crates.io/crates/taplo-cli?semver/major}`, true},
		{`A: taplo-cli@0.10.0 # kpt-set: taplo-cli@${https://crates.io/crates/taplo-cli}`, true},
		{`A: 1.0.0 # kpt-set: ${https://www.npmjs.com/package/x}`, true},
		// The forms a pin would sit inert under: each fails the run instead.
		{`A: 0.10.0 # kpt-set: ${https://crates.io/crates/taplo-cli/}`, false},
		{`A: 0.10.0 # kpt-set: ${https://crates.io/taplo-cli}`, false},
		{`A: 0.10.0 # kpt-set: ${http://crates.io/crates/taplo-cli}`, false},
		{`A: 0.10.0 # kpt-set: ${https://index.crates.io/ta/pl/taplo-cli}`, false},
		{`A: 0.10.0 # kpt-set: ${crates.io/crates/taplo-cli}`, false},
	}
	for _, tt := range tests {
		node := yaml.MustParse(tt.line)
		_ = node.PipeE(yaml.SetAnnotation("config.kubernetes.io/path", "env.yaml"))

		err := transform.NewKind().CheckSetters([]*yaml.RNode{node})
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v, want ok = %v", tt.line, err, tt.ok)
		}

		if err != nil && !strings.Contains(err.Error(), "env.yaml") {
			t.Errorf("%s: error %q does not name the file", tt.line, err)
		}
	}
}
