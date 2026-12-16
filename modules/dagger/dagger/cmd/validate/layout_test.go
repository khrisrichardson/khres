// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestMissingReadmes(t *testing.T) {
	const (
		proj     = "modules/o/r"
		other    = "modules/p/q"
		readme   = "/README.md"
		cmd      = "/cmd/"
		internal = ".dagger/modules/mod"
		lib      = "modules/example/lib"
	)

	tests := []struct {
		name    string
		paths   []string
		readmes []string
		want    []string
	}{
		{"none", nil, nil, nil},
		{
			"documented",
			[]string{proj + cmd + "tool", proj + readme},
			[]string{proj + readme},
			nil,
		},
		{"undocumented", []string{other + cmd}, []string{proj + readme}, []string{other}},
		{"two entries, one project", []string{proj + cmd, proj + "/pkg/"}, nil, []string{proj}},
		{"a library, no module", []string{lib + "/go.mod"}, nil, []string{lib}},
		{"outside modules", []string{internal + "/main.go"}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := missingReadmes(tt.paths, tt.readmes); !slices.Equal(got, tt.want) {
				t.Errorf("missingReadmes() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMisnamedModules(t *testing.T) {
	const (
		proj = "modules/o/r/cmd/"
		qfn  = "modules/p/q/cmd/transform/.dagger"
	)

	tests := []struct {
		name    string
		modules map[string]string
		want    []string
	}{
		{"tool", map[string]string{"tool": proj + "tool"}, nil},
		{"role", map[string]string{"r-validate": proj + "validate"}, nil},
		{
			"role of a dotted repo",
			map[string]string{"r-org-validate": "modules/o/r.org/cmd/validate"},
			nil,
		},
		{
			"role of a dotted repo misnamed",
			map[string]string{"r.org-validate": "modules/o/r.org/cmd/validate"},
			[]string{"modules/o/r.org/cmd/validate: r.org-validate, want r-org-validate"},
		},
		{
			"krm function",
			map[string]string{"q-transform": qfn},
			nil,
		},
		{"outside modules", map[string]string{"mod": ".dagger/modules/mod"}, nil},
		{
			"tool misnamed",
			map[string]string{"too-l": proj + "tool"},
			[]string{proj + "tool: too-l, want tool"},
		},
		{
			"role misnamed",
			map[string]string{"tool-validate": proj + "validate"},
			[]string{proj + "validate: tool-validate, want r-validate"},
		},
		{
			"krm function misnamed",
			map[string]string{"q-transformer": qfn},
			[]string{qfn + ": q-transformer, want q-transform"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := misnamedModules(tt.modules); !slices.Equal(got, tt.want) {
				t.Errorf("misnamedModules() = %q, want %q", got, tt.want)
			}
		})
	}
}
