// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"
)

// A draft is no release yet, and a file with no digest could be any file.
func TestPublished(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	made := releases.Release{TagName: "v1.0.0", Assets: []releases.Asset{
		{Name: "a.txt", Digest: digest}, {Name: "b.txt", Digest: digest},
	}}

	got, err := published([]releases.Release{
		{TagName: "v1.1.0", Draft: true, Assets: []releases.Asset{{Name: "a.txt"}}},
		made,
		{TagName: "v0.9.0"},
	})
	want := []Published{
		{Version: "v1.0.0", Files: []string{"a.txt@" + digest, "b.txt@" + digest}},
		{Version: "v0.9.0"},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("published = %v, %v; want %v", got, err, want)
	}

	made.Assets[1].Digest = ""
	if got, err = published([]releases.Release{made}); err == nil ||
		!strings.Contains(err.Error(), "b.txt of v1.0.0") {
		t.Errorf("published = %v, %v; want an error that names the file", got, err)
	}
}
