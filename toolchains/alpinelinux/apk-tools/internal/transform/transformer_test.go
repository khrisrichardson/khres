// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
)

// Versions used across the tests.
const (
	apkRelease  = "2.47.2-r0" // what the fake apk binary reports
	gitRelease  = "2.47.1-r0"
	oldPin      = "2.40.0-r0" // the version pinned before a run
	defaultArch = "x86_64"
)

const gitURL = "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git"

// pinsYAML is a ConfigMap pinning git through a setter named after the repository URL.
const pinsYAML = `apiVersion: v1
kind: ConfigMap
metadata:
  name: pins
  annotations:
    config.kubernetes.io/path: pins.yaml
data:
  git: ` + oldPin + ` # kpt-set: ${` + gitURL + `}
  arch: unset # kpt-set: ${` + gitURL + `?arch}
`

func parse(t *testing.T, s string) *yaml.RNode {
	t.Helper()

	n, err := yaml.Parse(s)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	return n
}

func field(t *testing.T, n *yaml.RNode, path ...string) string {
	t.Helper()

	v, err := n.Pipe(yaml.Lookup(path...))
	if err != nil || v == nil {
		t.Fatalf("lookup %v: %v", path, err)
	}

	return yaml.GetValue(v)
}

// checkSelectors fails t unless got matches want on path, name and namespace.
func checkSelectors(t *testing.T, got, want []krm.TargetSelector) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("selectors = %+v, want %+v", got, want)
	}

	for i := range want {
		if got[i].Path != want[i].Path || got[i].Name != want[i].Name ||
			got[i].Namespace != want[i].Namespace {
			t.Errorf("selector %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestNewWiresTransformerIntoEngine(t *testing.T) {
	tr := &v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		ApkRepository: &v1alpha1.ApkRepository{URL: gitURL},
		Paths:         []string{"data.git"},
		Targets: []krm.TargetSelector{
			{Path: "a.yaml", Name: "a", Namespace: "ns"},
			{Name: "b"},
		},
	}}
	tr.Name = pkgGit
	idx := krm.NewIndex(nil)
	e := New(tr, idx, fakeLister{})

	if e.Name != pkgGit || e.Base.Index != idx {
		t.Error("engine does not keep its Transformer's name and index")
	}

	if e.Base.Name != gitURL {
		t.Errorf("engine name = %q, want the repository URL", e.Base.Name)
	}
	// New applies the API defaults.
	if tr.Spec.ApkRepository.Name != pkgGit || tr.Spec.ApkRepository.Arch != defaultArch {
		t.Errorf("defaults not applied: %+v", tr.Spec.ApkRepository)
	}

	checkSelectors(t, e.Base.Selectors,
		[]krm.TargetSelector{{Path: "a.yaml", Name: "a", Namespace: "ns"}, {Name: "b"}})

	if len(e.Base.Paths) != 1 || e.Base.Paths[0] != "data.git" {
		t.Errorf("paths = %v, want [data.git]", e.Base.Paths)
	}

	if got := e.Base.NameFn(&provider.ApkMetadata{Version: gitRelease}); got != gitRelease {
		t.Errorf("NameFn = %q, want the version", got)
	}

	if e.Base.Status == nil || e.Base.Status.Resolved != nil {
		t.Errorf("status = %+v, want empty", e.Base.Status)
	}
}

func TestNewWithoutTargetsSelectsEverything(t *testing.T) {
	e := New(&v1alpha1.Transformer{}, krm.NewIndex(nil), fakeLister{})
	if len(e.Base.Selectors) != 1 || e.Base.Selectors[0].Path != "" ||
		e.Base.Selectors[0].Name != "" {
		t.Errorf("selectors = %+v, want one catch-all selector", e.Base.Selectors)
	}
}

func TestDefaultDelegatesToConfig(t *testing.T) {
	tr := &v1alpha1.Transformer{}
	e := New(tr, krm.NewIndex(nil), fakeLister{})
	tr.Spec.ApkRepository = nil

	if err := e.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if tr.Spec.ApkRepository == nil || tr.Spec.ApkRepository.Arch != defaultArch {
		t.Errorf("Default did not default the config: %+v", tr.Spec.ApkRepository)
	}
}

// collected returns an engine for gitURL that has collected versions from lister.
func collected(
	t *testing.T, items []*yaml.RNode, lister provider.Lister,
) *ktransform.ListEngine[*provider.ApkMetadata] {
	t.Helper()

	e := New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		ApkRepository: &v1alpha1.ApkRepository{URL: gitURL},
	}}, krm.NewIndex(items), lister)
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	return e
}

func TestApplyWritesResolvedVersionIntoSetter(t *testing.T) {
	node := parse(t, pinsYAML)
	items := []*yaml.RNode{node}
	e := collected(t, items, fakeLister{gitRelease, apkRelease, "2.48.0_rc1-r0"})

	if err := e.Apply(items); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := field(t, node, "data", "git"); got != apkRelease {
		t.Errorf("data.git = %q, want 2.47.2-r0", got)
	}

	res := e.Base.Results()
	if len(res) != 1 || !strings.Contains(res[0].Message, "updated to 2.47.2-r0") {
		t.Errorf("results = %v, want one update result", res)
	}
}

func TestApplyWritesPaths(t *testing.T) {
	node := parse(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: p\ndata:\n  v: old\n")
	items := []*yaml.RNode{node}
	e := collected(t, items, fakeLister{gitRelease})
	e.Base.Paths = []string{"data.v"}

	if err := e.Apply(items); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := field(t, node, "data", "v"); got != gitRelease {
		t.Errorf("data.v = %q, want 2.47.1-r0", got)
	}
}

// With no version to write, Apply fails as CollectData did, and changes nothing: a
// pin left as it is would read as current while it goes stale.
func TestApplyWithoutVersionsFails(t *testing.T) {
	node := parse(t, pinsYAML)
	items := []*yaml.RNode{node}

	e := New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		ApkRepository: &v1alpha1.ApkRepository{URL: gitURL},
	}}, krm.NewIndex(items), fakeLister{})
	if err := e.CollectData(context.Background()); err == nil ||
		!strings.Contains(err.Error(), noneSelectable) {
		t.Errorf("CollectData error = %v, want %q", err, noneSelectable)
	}

	if err := e.Apply(items); err == nil {
		t.Error("Apply succeeded with no version to write, want a failure")
	}

	if got := field(t, node, "data", "git"); got != oldPin {
		t.Errorf("data.git = %q, want it unchanged", got)
	}
}

// A `${<url>?arch}` setter receives the architecture of the winner.
func TestApplyWritesMetadataSetters(t *testing.T) {
	node := parse(t, pinsYAML)
	items := []*yaml.RNode{node}
	e := collected(t, items, fakeLister{gitRelease})
	e.Base.Status.Resolved.Data.Arch = defaultArch

	if err := e.Apply(items); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if got := field(t, node, "data", "arch"); got != defaultArch {
		t.Errorf("data.arch = %q, want x86_64", got)
	}
}
