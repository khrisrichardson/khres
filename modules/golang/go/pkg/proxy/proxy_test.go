// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package proxy_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/proxy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The go command asks what the update policy writes, and its own hosts without one.
func TestOf(t *testing.T) {
	for contents, want := range map[string]proxy.Hosts{
		"":                    {},
		"packageRules: []\n":  {},
		"env: {GOSUMDB: off}": {ChecksumDatabase: "off"},
		"env: {GOPROXY: 'https://go.example.com/mirror|direct', GOSUMDB: sum.golang.google.cn}": {
			Proxy: "https://go.example.com/mirror|direct", ChecksumDatabase: "sum.golang.google.cn",
		},
	} {
		got, err := proxy.Of(t.Context(), tree.Files{proxy.File: contents})
		if err != nil || got != want {
			t.Errorf("Of(%q) = %+v, %v; want %+v", contents, got, err, want)
		}
	}

	if got, err := proxy.Of(t.Context(), tree.Files{}); err != nil || got != (proxy.Hosts{}) {
		t.Errorf("Of without a policy = %+v, %v; want none", got, err)
	}
}

// A policy that cannot be read is an error, since what is to be asked is not known.
func TestOfUnread(t *testing.T) {
	if got, err := proxy.Of(t.Context(), tree.Files{
		proxy.File: "env: {GOPROXY: 'ftp://go.example.com'}",
	}); err == nil {
		t.Errorf("Of = %+v; want an error", got)
	}
}
