// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"slices"
	"testing"
)

// TestParse keeps every non-loopback entry, by address, and skips comments.
func TestParse(t *testing.T) {
	const hosts = `127.0.0.1	localhost dagger
::1	localhost ip6-localhost ip6-loopback
10.87.6.227	discovery # a service binding
10.87.6.228	controlplane cp
# 10.0.0.1 commented
`

	want := map[string][]string{
		"10.87.6.227": {"discovery"},
		"10.87.6.228": {"controlplane", "cp"},
	}
	if got := parse([]byte(hosts)); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("parse = %v, want %v", got, want)
	}
}

// TestWithHosts appends one StaticHostConfig per address, in address order,
// with sorted, distinct names, after a config that may lack a final newline.
func TestWithHosts(t *testing.T) {
	got, err := withHosts([]byte("version: v1alpha1"), map[string][]string{
		"10.87.6.228": {"worker", "controlplane", "worker"},
		"10.87.6.227": {"discovery"},
	})
	if err != nil {
		t.Fatal(err)
	}

	const want = `version: v1alpha1
---
apiVersion: v1alpha1
kind: StaticHostConfig
name: 10.87.6.227
hostnames:
    - discovery
---
apiVersion: v1alpha1
kind: StaticHostConfig
name: 10.87.6.228
hostnames:
    - controlplane
    - worker
`
	if string(got) != want {
		t.Errorf("withHosts =\n%s\nwant\n%s", got, want)
	}
}
