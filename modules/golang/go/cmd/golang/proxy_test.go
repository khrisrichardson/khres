// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strings"
	"testing"
)

// A module proxy or a checksum database with a login is refused before the go command could
// get it, and the error does not repeat it.
func TestGolang_WithModuleProxy_Login(t *testing.T) {
	const secret = "planted"

	for _, c := range []struct{ proxy, database string }{
		{proxy: "https://reader:" + secret + "@go.example.com"},
		{proxy: "https://go.example.com,https://" + secret + "@other.example.com|direct"},
		{database: "sum.golang.org https://reader:" + secret + "@sum.example.com"},
	} {
		got, err := (&Golang{}).WithModuleProxy(c.proxy, c.database)
		if got != nil || !errors.Is(err, errProxyLogin) || strings.Contains(err.Error(), secret) {
			t.Errorf("WithModuleProxy(%q, %q) = %v, %v; want %v", c.proxy, c.database, got, err,
				errProxyLogin)
		}
	}
}

// Without a module proxy or a checksum database nothing changes: the public ones are asked.
func TestGolang_WithModuleProxy_None(t *testing.T) {
	before := Golang{WorkDir: "library"}

	got, err := before.WithModuleProxy("", "")
	if err != nil || *got != before {
		t.Errorf("WithModuleProxy of none = %+v, %v; want %+v", got, err, before)
	}
}
