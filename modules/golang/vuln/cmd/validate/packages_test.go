// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	wolfi "github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/vulnerability"
)

// Versions of the Wolfi package the verdict tests pin and fix.
const (
	pinnedNode = "26.14.0-r0"
	nextNode   = "26.15.0-r0"
	laterNode  = "26.16.0-r1"
)

const (
	// listedBy is a database that lists a fix.
	listedBy = "osv.dev"

	cga1 = "CGA-1"
	cga2 = "CGA-2"
)

// packagesVerdict fails on a vulnerability that a version above the pin fixes,
// naming the version that fixes them all, in Wolfi's version order, and
// passes one no version above the pin fixes.
func TestPackagesVerdict(t *testing.T) {
	const node = "nodejs-26"

	tests := map[string]struct {
		fixed       map[string][]string
		unpublished wolfi.Unpublished
		want        []string
	}{
		"no vulnerabilities":  {},
		"fixed below the pin": {fixed: map[string][]string{"26.2.0-r0": {cga1}}},
		"fixed at the pin":    {fixed: map[string][]string{pinnedNode: {cga1}}},
		"fixed above": {
			fixed: map[string][]string{nextNode: {cga1}},
			want: []string{
				"pkg:apk/wolfi/nodejs-26@" + pinnedNode + ": " + rulePackageFixed,
				"is affected by CGA-1, which " + nextNode + " fixes: move its pin",
			},
		},
		// 26.9.0 is below the pin as a version, but above it as a string.
		"version order, not string order": {
			fixed: map[string][]string{"26.9.0-r0": {cga2}, laterNode: {cga1}},
			want:  []string{"is affected by CGA-1, which " + laterNode + " fixes: move its pin"},
		},
		"the fix that clears them all": {
			fixed: map[string][]string{nextNode: {cga1}, laterNode: {cga2}},
			want:  []string{"is affected by CGA-1, CGA-2, which " + laterNode + " fixes"},
		},
		"a fix the index lacks": {
			fixed:       map[string][]string{nextNode: {cga1}},
			unpublished: wolfi.Unpublished{Source: listedBy},
			want:        []string{"which " + nextNode + " fixes, but Wolfi's index has neither", listedBy},
		},
		"a fix the index has a later version of": {
			fixed:       map[string][]string{nextNode: {cga1}},
			unpublished: wolfi.Unpublished{Next: laterNode, Source: listedBy},
			want:        []string{"is affected by CGA-1, which " + laterNode + " fixes: move its pin"},
		},
		"unparsable version": {
			fixed: map[string][]string{"not a version": {cga1}},
			want:  []string{"pinned Wolfi package nodejs-26 " + pinnedNode, "not a version"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			fixes := &wolfi.Fixes{Packages: map[string]map[string][]string{node: tt.fixed}}
			if tt.unpublished.Source != "" {
				fixes.Unpublished = map[string]map[string]wolfi.Unpublished{
					node: {nextNode: tt.unpublished},
				}
			}

			found, err := packagesVerdict([]wolfiPackage{{name: node, version: pinnedNode}}, fixes)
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
