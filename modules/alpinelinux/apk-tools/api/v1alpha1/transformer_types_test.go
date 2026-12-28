// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// A "+" in a package name, as in libstdc++, is not an encoded space.
func TestDefaultKeepsPlusInPackageName(t *testing.T) {
	tr := &v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{ApkRepository: &v1alpha1.ApkRepository{
		URL: "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=libstdc++",
	}}}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.ApkRepository.Name; got != "libstdc++" {
		t.Errorf("name = %q, want libstdc++", got)
	}
}

func TestDefaultFillsRepositoryFromName(t *testing.T) {
	tr := &v1alpha1.Transformer{}

	tr.Name = "https://dl-cdn.alpinelinux.org/alpine?branch=edge&repo=community&name=jq"
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	want := v1alpha1.ApkRepository{
		URL:    tr.Name,
		Branch: "edge",
		Repo:   "community",
		Name:   "jq",
		Arch:   archX8664,
	}
	if got := *tr.Spec.ApkRepository; got != want {
		t.Errorf("repository = %+v, want %+v", got, want)
	}
	// Default adds no filter or policy: apk versions such as 1.1.1w-r1 are not SemVer.
	if tr.Spec.Filter != nil || tr.Spec.Policy != nil {
		t.Errorf("Default set filter %+v and policy %+v, want neither", tr.Spec.Filter, tr.Spec.Policy)
	}
}

func TestDefaultReadsArchFromURL(t *testing.T) {
	tr := &v1alpha1.Transformer{}

	tr.Name = "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git&arch=aarch64"
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.ApkRepository.Arch; got != "aarch64" {
		t.Errorf("arch = %q, want the URL's aarch64, not the default", got)
	}
}

func TestDefaultKeepsExplicitFields(t *testing.T) {
	repo := v1alpha1.ApkRepository{
		URL:    "https://dl-cdn.alpinelinux.org/alpine?branch=edge&repo=community&name=jq",
		Branch: "v3.20",
		Repo:   "main",
		Name:   pkgGit,
		Arch:   "aarch64",
	}

	tr := &v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{ApkRepository: &repo}}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := *tr.Spec.ApkRepository; got != repo {
		t.Errorf("repository = %+v, want it unchanged", got)
	}
}

func TestDefaultWithoutURL(t *testing.T) {
	tr := &v1alpha1.Transformer{}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := *tr.Spec.ApkRepository; got != (v1alpha1.ApkRepository{Arch: archX8664}) {
		t.Errorf("repository = %+v, want only the default arch", got)
	}
}

func TestDefaultIgnoresUnparsableURL(t *testing.T) {
	tr := &v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{ApkRepository: &v1alpha1.ApkRepository{
		URL: "https://dl-cdn.alpinelinux.org/alpine?name=%zz",
	}}}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.ApkRepository.Name; got != "" {
		t.Errorf("name = %q, want empty for an unparsable query", got)
	}

	tr = &v1alpha1.Transformer{
		Spec: v1alpha1.TransformerSpec{ApkRepository: &v1alpha1.ApkRepository{URL: "http://[::1"}},
	}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.ApkRepository.Arch; got != archX8664 {
		t.Errorf("arch = %q, want x86_64", got)
	}
}

func TestNewVirtualTransformer(t *testing.T) {
	u := "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git"
	tr := v1alpha1.NewVirtualTransformer(u)

	if tr.APIVersion != v1alpha1.Group+"/"+v1alpha1.Version || tr.Kind != v1alpha1.KindTransformer ||
		tr.Name != u {
		t.Errorf("type meta = %s %s %s", tr.APIVersion, tr.Kind, tr.Name)
	}

	want := v1alpha1.ApkRepository{
		URL: u, Branch: "v3.23", Repo: "main", Name: pkgGit, Arch: archX8664,
	}
	if got := *tr.Spec.ApkRepository; got != want {
		t.Errorf("repository = %+v, want %+v", got, want)
	}

	if len(tr.Spec.Targets) != 1 || tr.Spec.Targets[0] != (krm.TargetSelector{}) {
		t.Errorf("targets = %+v, want one catch-all selector", tr.Spec.Targets)
	}

	if tr.Spec.Policy != nil || tr.Spec.Filter != nil {
		t.Errorf("virtual transformer set policy %+v / filter %+v", tr.Spec.Policy, tr.Spec.Filter)
	}
}
