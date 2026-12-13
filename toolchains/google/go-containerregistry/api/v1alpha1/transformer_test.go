// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"regexp"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestDefaultFillsEmptySpec(t *testing.T) {
	tr := &Transformer{}
	tr.Name = imageDistrolessBase

	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.OciRepository.Name; got != imageDistrolessBase {
		t.Errorf("ociRepository.name = %q, want the transformer name", got)
	}

	if tr.Spec.Filter.RegExp == nil || tr.Spec.Filter.RegExp.Expr == "" {
		t.Fatal("filter regexp not defaulted")
	}

	if tr.Spec.Policy.SemVer == nil || tr.Spec.Policy.SemVer.Constraints != "*" {
		t.Errorf("policy = %+v, want semver *", tr.Spec.Policy)
	}
}

func TestDefaultKeepsUserSettings(t *testing.T) {
	tr := &Transformer{Spec: TransformerSpec{
		OciRepository: &OciRepository{Name: "quay.io/org/app"},
		Filter:        &version.Filter{Equals: &version.Equals{Value: "1.0.0"}},
		Policy:        &version.Policy{Numerical: &version.Numerical{Order: "ASC"}},
	}}
	tr.Name = "ignored"

	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	if got := tr.Spec.OciRepository.Name; got != "quay.io/org/app" {
		t.Errorf("ociRepository.name = %q, want quay.io/org/app", got)
	}

	if tr.Spec.Filter.RegExp != nil {
		t.Errorf("filter regexp = %+v, want none next to an equals filter", tr.Spec.Filter.RegExp)
	}

	if tr.Spec.Policy.SemVer != nil {
		t.Errorf("semver policy = %+v, want none next to a numerical policy", tr.Spec.Policy.SemVer)
	}
}

// The default filter accepts semver tags, with or without a v prefix, and rejects others.
func TestDefaultFilterMatchesSemverTags(t *testing.T) {
	tr := &Transformer{}
	if err := tr.Default(); err != nil {
		t.Fatalf("Default: %v", err)
	}

	re := regexp.MustCompile(tr.Spec.Filter.RegExp.Expr)

	for tag, want := range map[string]bool{
		"3.23.8":          true,
		"v1.2.3":          true,
		"1.0.0-alpha.1":   true,
		"1.0.0+build.5":   true,
		tagLatest:         false,
		"3.23":            false,
		"3.23.8-alpine":   true,
		"sha256-abc.sig":  false,
		"01.2.3":          false,
		"edge-2026-11-01": false,
	} {
		if got := re.MatchString(tag); got != want {
			t.Errorf("filter on %q = %v, want %v", tag, got, want)
		}
	}
}

func TestSchemaParsesEmbeddedCRD(t *testing.T) {
	schema, err := (&Transformer{}).Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}

	if schema == nil {
		t.Fatal("schema is nil")
	}

	spec, ok := schema.Properties["spec"]
	if !ok {
		t.Fatalf("schema has no spec property: %v", schema.Properties)
	}

	for _, field := range []string{"ociRepository", "gitRef", "filter", "policy"} {
		if _, found := spec.Properties[field]; !found {
			t.Errorf("spec schema lacks %q", field)
		}
	}
}

func TestNewVirtualTransformer(t *testing.T) {
	// No image gets a ceiling from its path, whatever its registry: an image's path
	// names no repository it is built from.
	tests := []struct {
		image   string
		wantRef string
	}{
		{"docker.io/library/postgres", ""},
		{"quay.io/prometheus/node-exporter", ""},
		{"ghcr.io/fluxcd/flux-cli", ""},
		{"public.ecr.aws/karpenter/controller", ""},
		{imageDistrolessBase, ""},
		{"docker.io/alpine", ""},
	}
	for _, tt := range tests {
		t.Run(tt.image, func(t *testing.T) {
			tr := NewVirtualTransformer(tt.image)

			if tr.APIVersion != Group+"/"+Version || tr.Kind != KindTransformer {
				t.Errorf("type = %s %s", tr.APIVersion, tr.Kind)
			}

			if tr.Name != tt.image || tr.Spec.OciRepository.Name != tt.image {
				t.Errorf("name = %q, repo = %q, want %q",
					tr.Name, tr.Spec.OciRepository.Name, tt.image)
			}

			if tr.Spec.GitRef != tt.wantRef {
				t.Errorf("gitRef = %q, want %q", tr.Spec.GitRef, tt.wantRef)
			}

			if len(tr.Spec.Targets) != 1 {
				t.Errorf("targets = %v, want one match-all selector", tr.Spec.Targets)
			}
			// Default ran: the filter is set.
			if tr.Spec.Filter == nil || tr.Spec.Filter.RegExp == nil {
				t.Error("filter not defaulted")
			}
		})
	}
}

// TestLoadFunctionConfig loads Transformers the way the batch processor does: validated
// against the CRD schema, defaulted, then validated by Validate.
func TestLoadFunctionConfig(t *testing.T) {
	const header = "apiVersion: go-containerregistry.google.khres.dev/v1alpha1\n" +
		"kind: Transformer\nmetadata:\n"

	tests := map[string]struct {
		doc     string
		wantErr string
	}{
		"name only": {doc: "  name: " + imageDistrolessBase + "\n"},
		"targets without a gvk": {doc: "  name: n\nspec:\n  ociRepository:\n    name: " +
			imageDistrolessBase + "\n  targets:\n  - path: deploy.yaml\n"},
		"two filters": {
			doc:     "  name: n\nspec:\n  filter:\n    equals: {value: v1}\n    regexp: {expr: v}\n",
			wantErr: "only one of",
		},
		"bad constraints": {
			doc:     "  name: n\nspec:\n  policy:\n    semver: {constraints: '>>1'}\n",
			wantErr: "spec.policy.semver.constraints",
		},
		"wrong type": {doc: "  name: n\nspec:\n  ociRepository: not-a-map\n", wantErr: "ociRepository"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tr := &Transformer{}

			err := framework.LoadFunctionConfig(yaml.MustParse(header+tt.doc), tr)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadFunctionConfig() error = %v", err)
				}

				if tr.Spec.OciRepository.Name == "" || tr.Spec.Policy.SemVer == nil {
					t.Errorf("not defaulted: %+v", tr.Spec)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadFunctionConfig() error = %v, want one about %s", err, tt.wantErr)
			}
		})
	}
}

// Without a name, nothing names the image.
func TestValidateNeedsImage(t *testing.T) {
	tr := &Transformer{}

	_ = tr.Default()
	if err := tr.Validate(); err == nil || !strings.Contains(err.Error(), "ociRepository.name") {
		t.Errorf("Validate() = %v, want an ociRepository.name error", err)
	}
}
