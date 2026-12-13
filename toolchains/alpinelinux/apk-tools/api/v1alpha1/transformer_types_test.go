// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// A "+" in a package name, as in libstdc++, is not an encoded space.
func TestDefaultKeepsPlusInPackageName(t *testing.T) {
	tr := &Transformer{Spec: TransformerSpec{ApkRepository: &ApkRepository{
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
	tr := &Transformer{}

	tr.Name = "https://dl-cdn.alpinelinux.org/alpine?branch=edge&repo=community&name=jq"
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	want := ApkRepository{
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
	tr := &Transformer{}

	tr.Name = "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git&arch=aarch64"
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.ApkRepository.Arch; got != "aarch64" {
		t.Errorf("arch = %q, want the URL's aarch64, not the default", got)
	}
}

func TestDefaultKeepsExplicitFields(t *testing.T) {
	repo := ApkRepository{
		URL:    "https://dl-cdn.alpinelinux.org/alpine?branch=edge&repo=community&name=jq",
		Branch: "v3.20",
		Repo:   "main",
		Name:   pkgGit,
		Arch:   "aarch64",
	}

	tr := &Transformer{Spec: TransformerSpec{ApkRepository: &repo}}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := *tr.Spec.ApkRepository; got != repo {
		t.Errorf("repository = %+v, want it unchanged", got)
	}
}

func TestDefaultWithoutURL(t *testing.T) {
	tr := &Transformer{}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := *tr.Spec.ApkRepository; got != (ApkRepository{Arch: archX8664}) {
		t.Errorf("repository = %+v, want only the default arch", got)
	}
}

func TestDefaultIgnoresUnparsableURL(t *testing.T) {
	tr := &Transformer{Spec: TransformerSpec{ApkRepository: &ApkRepository{
		URL: "https://dl-cdn.alpinelinux.org/alpine?name=%zz",
	}}}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.ApkRepository.Name; got != "" {
		t.Errorf("name = %q, want empty for an unparsable query", got)
	}

	tr = &Transformer{Spec: TransformerSpec{ApkRepository: &ApkRepository{URL: "http://[::1"}}}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.ApkRepository.Arch; got != archX8664 {
		t.Errorf("arch = %q, want x86_64", got)
	}
}

func TestNewVirtualTransformer(t *testing.T) {
	u := "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git"
	tr := NewVirtualTransformer(u)

	if tr.APIVersion != Group+"/"+Version || tr.Kind != KindTransformer || tr.Name != u {
		t.Errorf("type meta = %s %s %s", tr.APIVersion, tr.Kind, tr.Name)
	}

	want := ApkRepository{URL: u, Branch: "v3.23", Repo: "main", Name: pkgGit, Arch: archX8664}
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

// TestLoadFunctionConfig loads Transformers the way the batch processor does: validated
// against the CRD schema, defaulted, then validated by Validate.
func TestLoadFunctionConfig(t *testing.T) {
	const header = "apiVersion: apk-tools.alpinelinux.khres.dev/v1alpha1\n" +
		"kind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"query URL as the name": {
			doc: "  name: https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git\n",
		},
		"fields and targets": {doc: `  name: git
spec:
  apkRepository: {name: git, branch: v3.23, repo: main}
  targets:
  - gvk: {kind: ConfigMap}
`},
		"no package name": {
			doc:     "  name: https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main\n",
			wantErr: "spec.apkRepository.name",
		},
		"branch without repo": {
			doc:     "  name: git\nspec:\n  apkRepository: {name: git, branch: v3.23}\n",
			wantErr: "needs a branch and a repo",
		},
		"Wolfi URL as the name": {
			doc: "  name: https://packages.wolfi.dev/os?name=git\n",
		},
		"Alpine without a branch": {
			doc:     "  name: git\nspec:\n  apkRepository: {name: git}\n",
			wantErr: "needs a branch and a repo",
		},
		"Wolfi with a branch": {
			doc: "  name: git\nspec:\n  apkRepository:\n" +
				"    {url: 'https://packages.wolfi.dev/os?name=git', branch: v3.23, repo: main}\n",
			wantErr: "Wolfi has one rolling repository",
		},
		"a policy": {
			doc: "  name: git\nspec:\n  apkRepository: {name: git, branch: v3.23, repo: main}\n" +
				"  policy:\n    semver: {constraints: '*'}\n",
			wantErr: "spec.policy: must be unset",
		},
		"bad filter": {
			doc: "  name: git\nspec:\n  apkRepository: {name: git}\n" +
				"  filter:\n    regexp: {expr: '('}\n",
			wantErr: "spec.filter.regexp.expr",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tr := &Transformer{}

			err := framework.LoadFunctionConfig(yaml.MustParse(header+tt.doc), tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadFunctionConfig() error = %v", err)
				}

				if tr.Spec.ApkRepository.Name != pkgGit || tr.Spec.ApkRepository.Arch != archX8664 {
					t.Errorf("not defaulted: %+v", tr.Spec.ApkRepository)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadFunctionConfig() error = %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}

func TestSchema(t *testing.T) {
	s, err := (&Transformer{}).Schema()
	if err != nil {
		t.Fatalf("Schema() error = %v", err)
	}

	for _, field := range []string{"apkRepository", "gitRef", "filter", "policy", "targets", "paths"} {
		if _, ok := s.Properties["spec"].Properties[field]; !ok {
			t.Errorf("spec schema has no %q property", field)
		}
	}
}
