// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cbom

import (
	"net/url"
	"strings"
	"testing"
)

// FuzzParse checks that a function's name splits at one dot, into its package as the
// linker escaped it and the rest as written, and that the dot is in no type argument.
func FuzzParse(f *testing.F) {
	for _, name := range []string{
		"crypto/sha256.New",
		"crypto/internal/entropy/v1%2e0%2e0.Seed",
		"crypto/internal/fips140/ecdh.ECDH[go.shape.*crypto/internal/fips140/nistec.P256Point]",
		"type:.eq.crypto/sha256.digest",
		"main.main.func1",
		"runtime.(*mheap).alloc",
		"go.shape",
		"a%zz.b",
		"[a.b",
	} {
		f.Add(name)
	}

	f.Fuzz(func(t *testing.T, name string) {
		s, ok := parse(name)
		if !ok {
			return
		}

		head, whole := strings.CutSuffix(name, "."+s.rest)

		pkg, err := url.PathUnescape(head)
		if !whole || err != nil || pkg != s.pkg || strings.Contains(head, "[") {
			t.Errorf("parse(%q) = %+v", name, s)
		}
	})
}
