// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/providertest"
)

const (
	git     = "git"
	older   = "2.47.1-r0"
	current = "2.47.2-r0"
	aarch64 = "aarch64"
	x8664   = "x86_64"
)

// index lists two versions of git and one of curl.
var index = providertest.Index(older, git) + providertest.Index(current, git, "curl")

func versions(items []*provider.ApkMetadata) []string {
	out := make([]string, 0, len(items))
	for _, m := range items {
		out = append(out, m.Version)
	}

	return out
}

func wolfi(name, arch string) *v1alpha1.ApkRepository {
	url := "https://" + v1alpha1.WolfiHost + "/os?name=" + name

	return &v1alpha1.ApkRepository{URL: url, Name: name, Arch: arch}
}

// A Wolfi package's versions come from Wolfi's index for the configured
// architecture, never another.
func TestListReadsWolfiIndexForArch(t *testing.T) {
	r := providertest.Serve(t, index)

	items, err := r.List(context.Background(), wolfi(git, aarch64))
	if err != nil {
		t.Fatal(err)
	}

	if got, want := versions(items), []string{older, current}; !slices.Equal(got, want) {
		t.Errorf("versions = %v, want %v", got, want)
	}

	if items[0].Arch != aarch64 || items[0].Name != git {
		t.Errorf("metadata = %+v, want cfg's name and arch", items[0])
	}

	for _, p := range r.Requests() {
		if p != "/os/aarch64/APKINDEX.tar.gz" {
			t.Errorf("asked for %s, want only Wolfi's aarch64 index", p)
		}
	}
}

// An Alpine package's versions come from its branch and section.
func TestListReadsAlpineBranchAndRepo(t *testing.T) {
	r := providertest.Serve(t, index)
	cfg := &v1alpha1.ApkRepository{Branch: "v3.23", Repo: "main", Name: git, Arch: x8664}

	items, err := r.List(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 2 || items[0].Branch != "v3.23" || items[0].Repo != "main" {
		t.Errorf("items = %v, want two versions with cfg's branch and repo", versions(items))
	}

	for _, p := range r.Requests() {
		if p != "/alpine/v3.23/main/x86_64/APKINDEX.tar.gz" {
			t.Errorf("asked for %s, want only v3.23/main's x86_64 index", p)
		}
	}
}

// An index no trusted key signed is an error, never a package with no
// versions.
func TestListRejectsIndexSignedByAnotherKey(t *testing.T) {
	r := providertest.ServeUntrusted(t, index)

	_, err := r.List(context.Background(), wolfi(git, x8664))
	if err == nil || !strings.Contains(err.Error(), "signature") {
		t.Errorf("List = %v, want a signature error", err)
	}
}

func TestListWithoutPackageMatchesReturnsNothing(t *testing.T) {
	r := providertest.Serve(t, index)

	items, err := r.List(context.Background(), wolfi("zlib", x8664))
	if err != nil || len(items) != 0 {
		t.Errorf("List = %v, %v; want nothing", versions(items), err)
	}
}

// A version's build time, the index's t: field, is when it was released.
func TestListReadsBuildTime(t *testing.T) {
	built := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	r := providertest.Serve(t, "P:git\nV:"+current+"\nA:x86_64\nt:"+
		strconv.FormatInt(built.Unix(), 10)+"\n\n")

	items, err := r.List(context.Background(), wolfi(git, x8664))
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 || !items[0].Built.Equal(built) {
		t.Errorf("items = %+v, want %s built at %s", items, current, built)
	}
}
