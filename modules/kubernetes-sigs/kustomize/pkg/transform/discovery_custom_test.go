// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestNewDiscovery_DefaultAndCustomSignature(t *testing.T) {
	assert.Same(t, DefaultDiscoveryRegex, NewDiscovery([]string{testHost}, nil).SetterRegex)

	custom := regexp.MustCompile(`@source\((\S+)\)`)
	d := NewDiscovery([]string{testHost}, custom)
	assert.Same(t, custom, d.SetterRegex)

	node := yaml.MustParse(`apiVersion: v1
kind: ConfigMap
metadata:
  name: cm # @source(https://github.com/org/custom)
data:
  a: b # ${https://github.com/org/ignored}
`)
	assert.Equal(t, []string{"https://github.com/org/custom"}, d.ScanAST(node.YNode()))
}

func TestDefaultDiscoveryRegex_StripsSuffixes(t *testing.T) {
	d := NewDiscovery([]string{testHost}, nil)

	tests := []struct {
		comment string
		want    string
	}{
		{"# kpt-set: ${https://github.com/org/repo}", engineRepo},
		{"# kpt-set: ${https://github.com/org/repo?semver/major}", engineRepo},
		{"# kpt-set: ${github.com/org/image:tag}", "github.com/org/image"},
		{"# kpt-set: ${github.com/org/image@digest}", "github.com/org/image"},
		{"# kpt-set: nginx:${https://github.com/org/repo}", engineRepo},
		{"# ${   }", ""},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.comment, func(t *testing.T) {
			var want []string
			if tt.want != "" {
				want = []string{tt.want}
			}

			assert.Equal(t, want, d.extractURLs(tt.comment))
		})
	}
}

// TestDiscovery_HostAllowlistIsAnchored checks that a URL is accepted only when
// its host is an allowed host, not when an allowed host appears elsewhere.
func TestDiscovery_HostAllowlistIsAnchored(t *testing.T) {
	d := NewDiscovery([]string{testHost}, nil)
	for _, c := range []string{
		"# ${https://evil.example/github.com/org/repo}",
		"# ${https://github.com.evil.example/org/repo}",
		"# ${https://githubxcom/org/repo}",
	} {
		assert.Empty(t, d.extractURLs(c), c)
	}
}

// With no hosts, the allowlist accepts every host.
func TestDiscovery_NoHostsAllowsAny(t *testing.T) {
	d := NewDiscovery(nil, nil)
	assert.Equal(t, []string{"https://mirror.example/org/repo"},
		d.extractURLs("# ${https://mirror.example/org/repo}"))
}
