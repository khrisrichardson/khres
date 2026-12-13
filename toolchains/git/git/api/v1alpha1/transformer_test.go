// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

func TestDefault_Empty(t *testing.T) {
	tr := &Transformer{}
	tr.Name = "https://example.invalid/org/repo.git"

	if err := tr.Default(); err != nil {
		t.Fatalf("Default() error = %v", err)
	}

	g := tr.Spec.GitRepository
	if g == nil || g.Ref == nil {
		t.Fatalf("GitRepository not defaulted: %+v", g)
	}

	if g.URL != tr.Name {
		t.Errorf("URL = %q, want the name %q", g.URL, tr.Name)
	}

	if g.Ref.Type != refTypeTag || g.Ref.Name != "" {
		t.Errorf("Ref = %+v, want type tag and no name", *g.Ref)
	}

	if f := tr.Spec.Filter; f == nil || f.RegExp == nil || f.RegExp.Expr != version.SemVerExpr {
		t.Errorf("Filter = %+v, want the SemVer regexp", f)
	}

	if p := tr.Spec.Policy; p == nil || p.SemVer == nil || p.SemVer.Constraints != "*" {
		t.Errorf("Policy = %+v, want semver *", p)
	}

	if !reflect.DeepEqual(tr.Spec.Targets, []krm.TargetSelector{{}}) {
		t.Errorf("Targets = %+v, want one catch-all selector", tr.Spec.Targets)
	}
}

// preserveCase is one TestDefault_PreservesSetFields case: a spec with some fields set, and a
// check that Default left them alone.
type preserveCase struct {
	name  string
	spec  TransformerSpec
	check func(t *testing.T, s *TransformerSpec)
}

func TestDefault_PreservesSetFields(t *testing.T) {
	tests := slices.Concat(repositoryAndFilterCases(), policyAndTargetCases())

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := &Transformer{Spec: tt.spec}

			tr.Name = "n"
			if err := tr.Default(); err != nil {
				t.Fatalf("Default() error = %v", err)
			}

			tt.check(t, &tr.Spec)
		})
	}
}

// repositoryAndFilterCases covers the repository and filter fields.
func repositoryAndFilterCases() []preserveCase {
	equals := &version.Filter{Equals: &version.Equals{Value: "main"}}
	custom := &version.Filter{RegExp: &version.RegExp{Expr: "^release-"}}

	return []preserveCase{
		{
			name: "repository fields",
			spec: TransformerSpec{GitRepository: &GitRepository{
				URL: "https://example.invalid/other.git",
				Ref: &GitRef{Type: "branch"},
			}},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.GitRepository.URL != "https://example.invalid/other.git" {
					t.Errorf("URL overwritten: %q", s.GitRepository.URL)
				}

				if s.GitRepository.Ref.Type != "branch" {
					t.Errorf("Ref.Type overwritten: %q", s.GitRepository.Ref.Type)
				}
			},
		},
		{
			name: "equals filter gets no regexp",
			spec: TransformerSpec{Filter: equals},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.Filter != equals || s.Filter.RegExp != nil {
					t.Errorf("Filter = %+v, want the equals filter untouched", s.Filter)
				}
			},
		},
		{
			name: "custom regexp kept",
			spec: TransformerSpec{Filter: custom},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.Filter.RegExp.Expr != "^release-" {
					t.Errorf("Expr = %q", s.Filter.RegExp.Expr)
				}
			},
		},
		{
			name: "empty filter gets the SemVer regexp",
			spec: TransformerSpec{Filter: &version.Filter{}},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.Filter.RegExp == nil || s.Filter.RegExp.Expr != version.SemVerExpr {
					t.Errorf("Filter = %+v", s.Filter)
				}
			},
		},
	}
}

// policyAndTargetCases covers the policy and target fields.
func policyAndTargetCases() []preserveCase {
	targets := []krm.TargetSelector{{Name: "app"}}

	return []preserveCase{
		{
			name: "empty policy gets SemVer",
			spec: TransformerSpec{Policy: &version.Policy{}},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.Policy.SemVer == nil || s.Policy.SemVer.Constraints != "*" {
					t.Errorf("Policy = %+v", s.Policy)
				}
			},
		},
		{
			name: "alphabetical order defaults to DESC",
			spec: TransformerSpec{Policy: &version.Policy{Alphabetical: &version.Alphabetical{}}},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.Policy.Alphabetical.Order != version.OrderDesc || s.Policy.SemVer != nil {
					t.Errorf("Policy = %+v", s.Policy)
				}
			},
		},
		{
			name: "numerical order defaults to DESC",
			spec: TransformerSpec{Policy: &version.Policy{Numerical: &version.Numerical{}}},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.Policy.Numerical.Order != version.OrderDesc || s.Policy.SemVer != nil {
					t.Errorf("Policy = %+v", s.Policy)
				}
			},
		},
		{
			name: "explicit order kept",
			spec: TransformerSpec{Policy: &version.Policy{
				Numerical: &version.Numerical{Order: version.OrderAsc},
			}},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if s.Policy.Numerical.Order != version.OrderAsc {
					t.Errorf("Order = %q", s.Policy.Numerical.Order)
				}
			},
		},
		{
			name: "targets kept",
			spec: TransformerSpec{Targets: targets},
			check: func(t *testing.T, s *TransformerSpec) {
				t.Helper()

				if !reflect.DeepEqual(s.Targets, targets) {
					t.Errorf("Targets = %+v", s.Targets)
				}
			},
		},
	}
}

func TestDefault_PinnedRefSkipsFilterAndPolicy(t *testing.T) {
	tr := &Transformer{Spec: TransformerSpec{GitRepository: &GitRepository{
		URL: "https://example.invalid/org/repo.git",
		Ref: &GitRef{Name: "v1.0.0"},
	}}}

	if err := tr.Default(); err != nil {
		t.Fatalf("Default() error = %v", err)
	}

	if tr.Spec.Filter != nil || tr.Spec.Policy != nil {
		t.Errorf("Filter = %+v, Policy = %+v; want both nil for a pin",
			tr.Spec.Filter, tr.Spec.Policy)
	}

	if tr.Spec.GitRepository.Ref.Type != refTypeTag {
		t.Errorf("Ref.Type = %q, want tag", tr.Spec.GitRepository.Ref.Type)
	}
}

func TestDefault_Idempotent(t *testing.T) {
	tr := &Transformer{}
	tr.Name = "n"
	_ = tr.Default()
	first := tr.Spec
	_ = tr.Default()

	if !reflect.DeepEqual(first, tr.Spec) {
		t.Errorf("second Default() changed the spec: %+v -> %+v", first, tr.Spec)
	}
}

func TestSemverExpr(t *testing.T) {
	re := regexp.MustCompile(version.SemVerExpr)

	tests := map[string]bool{
		"v1.2.3":              true,
		"1.2.3":               true,
		"1.2":                 true,
		"v1":                  true,
		"1.2.3-rc.1+build.42": true,
		"0.0.0":               true,
		"01.2.3":              false,
		"v1.2.3.4":            false,
		"main":                false,
		"charts/foo/v1.2.3":   false,
		"1.2.3-":              false,
	}
	for name, want := range tests {
		if got := re.MatchString(name); got != want {
			t.Errorf("match(%q) = %v, want %v", name, got, want)
		}
	}

	m := re.FindStringSubmatch("v10.20.30-beta.1+exp")
	got := map[string]string{}

	for i, g := range re.SubexpNames() {
		if g != "" {
			got[g] = m[i]
		}
	}

	want := map[string]string{
		"major": "10", "minor": "20", "patch": "30",
		"prerelease": "beta.1", "buildmetadata": "exp",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %v, want %v", got, want)
	}
}

func TestNewVirtualTransformer(t *testing.T) {
	const url = "https://example.invalid/org/repo.git"

	tr := NewVirtualTransformer(url)

	if tr.APIVersion != Group+"/"+Version || tr.Kind != KindTransformer {
		t.Errorf("TypeMeta = %s %s", tr.APIVersion, tr.Kind)
	}

	if tr.Name != url || tr.Spec.GitRepository.URL != url {
		t.Errorf("Name = %q, URL = %q", tr.Name, tr.Spec.GitRepository.URL)
	}

	if tr.Spec.GitRepository.Ref.Type != refTypeTag {
		t.Errorf("Ref.Type = %q", tr.Spec.GitRepository.Ref.Type)
	}

	if tr.Spec.Policy.SemVer.Constraints != "*" {
		t.Errorf("Constraints = %q", tr.Spec.Policy.SemVer.Constraints)
	}

	if tr.Spec.Filter == nil || tr.Spec.Filter.RegExp.Expr != version.SemVerExpr {
		t.Errorf("Filter = %+v, want the defaulted SemVer regexp", tr.Spec.Filter)
	}

	if !reflect.DeepEqual(tr.Spec.Targets, []krm.TargetSelector{{}}) {
		t.Errorf("Targets = %+v", tr.Spec.Targets)
	}
}

func TestSchema(t *testing.T) {
	s, err := (&Transformer{}).Schema()
	if err != nil {
		t.Fatalf("Schema() error = %v", err)
	}

	if s == nil {
		t.Fatal("Schema() returned nil")
	}

	spec, ok := s.Properties["spec"]
	if !ok {
		t.Fatalf("schema has no spec property: %v", s.Properties)
	}

	for _, field := range []string{"gitRepository", "filter", "policy", "paths", "targets"} {
		if _, ok := spec.Properties[field]; !ok {
			t.Errorf("spec schema has no %q property", field)
		}
	}
}

// TestLoadFunctionConfig loads Transformers the way the batch processor does: validated
// against the CRD schema, defaulted, then validated by Validate.
func TestLoadFunctionConfig(t *testing.T) {
	const header = "apiVersion: git.git.khres.dev/v1alpha1\nkind: Transformer\nmetadata:\n"

	tests := []struct {
		name    string
		doc     string
		wantErr string
	}{
		{name: "name only", doc: "  name: https://example.invalid/org/repo.git\n"},
		{name: "pinned ref without a type", doc: `  name: n
spec:
  gitRepository:
    url: https://example.invalid/org/repo.git
    ref:
      name: main
  targets:
  - path: cm.yaml
`},
		{name: "unknown ref type", wantErr: "type", doc: `  name: n
spec:
  gitRepository:
    url: https://example.invalid/org/repo.git
    ref:
      type: note
`},
		{name: "no URL", wantErr: "spec.gitRepository.url", doc: "  name: not-a-url\n"},
		{name: "two policies", wantErr: "only one of", doc: `  name: https://example.invalid/org/repo.git
spec:
  policy:
    semver: {}
    alphabetical: {}
`},
		{name: "invalid filter", wantErr: "spec.filter.regexp.expr", doc: `  name: n
spec:
  gitRepository:
    url: https://example.invalid/org/repo.git
  filter:
    regexp:
      expr: "("
`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := &Transformer{}

			err := framework.LoadFunctionConfig(yaml.MustParse(header+tt.doc), tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadFunctionConfig() error = %v", err)
				}

				if tr.Spec.GitRepository.Ref.Type != refTypeTag {
					t.Errorf("not defaulted: %+v", tr.Spec.GitRepository)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadFunctionConfig() error = %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}
