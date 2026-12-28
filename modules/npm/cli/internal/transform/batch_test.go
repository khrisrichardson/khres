// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/npm/cli/internal/transform"
)

func TestCheckSetters(t *testing.T) {
	tests := []struct {
		line string
		ok   bool
	}{
		{`A: 1.0.0 # kpt-set: ${https://www.npmjs.com/package/markdownlint-cli2}`, true},
		{`A: 1.0.0 # kpt-set: ${https://www.npmjs.com/package/@commitlint/cli}`, true},
		{`A: x@1.0.0 # kpt-set: x@${https://www.npmjs.com/package/x}`, true},
		{`A: "1" # kpt-set: ${https://www.npmjs.com/package/x?semver/major}`, true},
		{`A: 1.0.0 # kpt-set: ${docker.io/alpine}`, true},
		// The forms a pin has sat inert under: each fails the run instead.
		{`A: 1.0.0 # kpt-set: ${https://npm.js/x}`, false},
		{`A: 1.0.0 # kpt-set: ${npm.js/x}`, false},
		{`A: 1.0.0 # kpt-set: ${https://registry.npmjs.org/x}`, false},
		{`A: 1.0.0 # kpt-set: ${https://www.npmjs.com/packages/x}`, false},
		{`A: 1.0.0 # kpt-set: ${https://www.npmjs.com/package/x/}`, false},
		{`A: 1.0.0 # kpt-set: ${http://www.npmjs.com/package/x}`, false},
		{`A: 1.0.0 # kpt-set: ${https://npmjs.com/package/x}`, false},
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
