// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
)

// Versions of the Wolfi package the verdict tests pin and fix.
const (
	pinnedNode = "26.14.0-r0"
	nextNode   = "26.15.0-r0"
	laterNode  = "26.16.0-r1"
)

// packagesVerdict fails on a vulnerability that a version above the pin fixes,
// naming the smallest version that fixes them all, in Wolfi's version order, and
// passes one no version above the pin fixes.
const (
	cga1 = "CGA-1"
	cga2 = "CGA-2"
)

func TestPackagesVerdict(t *testing.T) {
	node := osv.Package{Ecosystem: osv.Wolfi, Name: "nodejs-26", Version: pinnedNode}

	tests := map[string]struct {
		fixed map[string][]string
		want  []string
	}{
		"no vulnerabilities":   {},
		"pending upstream fix": {fixed: map[string][]string{cga1: nil}},
		"fixed below the pin":  {fixed: map[string][]string{cga1: {"26.2.0-r0"}}},
		"fixed above": {
			fixed: map[string][]string{cga1: {nextNode}, cga2: nil},
			want: []string{
				"pkg:apk/wolfi/nodejs-26@" + pinnedNode + ": " + rulePackageFixed,
				"1 known vulnerability that " + nextNode + " fixes (CGA-1)",
			},
		},
		// 26.9.0 is below the pin as a version, but above it as a string.
		"version order, not string order": {
			fixed: map[string][]string{cga1: {"26.9.0-r0", laterNode}},
			want:  []string{laterNode + " fixes (CGA-1)"},
		},
		"the fix that clears them all": {
			fixed: map[string][]string{cga1: {nextNode}, cga2: {laterNode}},
			want:  []string{"2 known vulnerabilities that " + laterNode + " fixes (CGA-1, CGA-2)"},
		},
		"unparsable version": {
			fixed: map[string][]string{cga1: {"not a version"}},
			want:  []string{cga1},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			in := map[osv.Package]map[string][]string{}
			if tt.fixed != nil {
				in[node] = tt.fixed
			}

			found, err := packagesVerdict(in)
			if err == nil {
				err = described(found)
			}

			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("packagesVerdict = %v, want nil", err)
				}

				return
			}

			if err == nil {
				t.Fatalf("packagesVerdict = nil, want %q", tt.want)
			}

			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("packagesVerdict = %v, want it to contain %q", err, w)
				}
			}
		})
	}
}
