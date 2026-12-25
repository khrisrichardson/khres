// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"golang.org/x/mod/semver"
)

// FuzzParseRelease checks that what a release's compatibility program printed reads as
// two versions and at least one image, each one word, or as an error.
func FuzzParseRelease(f *testing.F) {
	for _, out := range []string{
		"1.32.0 1.37.99\nghcr.io/siderolabs/kubelet\nregistry.k8s.io/kube-apiserver\n",
		"1.32.0 1.37.99\n",
		"1.32.0\nghcr.io/siderolabs/kubelet\n",
		"",
	} {
		f.Add(out)
	}

	f.Fuzz(func(t *testing.T, out string) {
		oldest, bound, images, err := parseRelease(out)
		if err != nil {
			if oldest != "" || bound != "" || images != nil {
				t.Errorf("parseRelease(%q) = %q, %q, %q with %v", out, oldest, bound, images, err)
			}

			return
		}

		if !semver.IsValid("v"+oldest) || !semver.IsValid("v"+bound) || len(images) == 0 {
			t.Errorf("parseRelease(%q) = %q, %q, %q", out, oldest, bound, images)
		}

		for _, image := range images {
			if len(strings.Fields(image)) != 1 {
				t.Errorf("parseRelease(%q) reads the image %q", out, image)
			}
		}
	})
}

// FuzzParsePackages checks that each package of the module's own is one of the graph,
// with a module, and that every module is a package's of the graph.
func FuzzParsePackages(f *testing.F) {
	f.Add(portPackages)
	f.Add("fmt |errors\nexample.com/a example.com true|fmt\nexample.com/b example.com false|\n")
	f.Add("|\n a|b|c\n")

	f.Fuzz(func(t *testing.T, out string) {
		graph := parsePackages(out)

		for _, pkg := range graph.own {
			if _, ok := graph.imports[pkg]; !ok || graph.module[pkg] == "" {
				t.Errorf("parsePackages(%q): %q is the module's own and not in the graph", out, pkg)
			}
		}

		for pkg, module := range graph.module {
			if _, ok := graph.imports[pkg]; !ok || module == "" {
				t.Errorf("parsePackages(%q): %q has the module %q and no imports", out, pkg, module)
			}
		}
	})
}
