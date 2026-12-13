// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"testing"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
)

// TestVulnerable asks osv.dev of Wolfi packages and those of an Alpine release
// branch, and of no other branch, which osv.dev has no ecosystem for.
func TestVulnerable(t *testing.T) {
	for _, c := range []struct {
		url  string
		want bool
	}{
		{"https://" + v1alpha1.WolfiHost + "/os?name=git", true},
		{"https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git", true},
		{"https://dl-cdn.alpinelinux.org/alpine?branch=edge&repo=main&name=git", false},
	} {
		tr := v1alpha1.NewVirtualTransformer(c.url)
		if err := tr.Default(); err != nil {
			t.Fatal(err)
		}

		if got := vulnerable(tr.Spec.ApkRepository) != nil; got != c.want {
			t.Errorf("%s: vulnerable set = %v, want %v", c.url, got, c.want)
		}
	}
}
