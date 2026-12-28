// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

func TestDefaultFillsEmptySpec(t *testing.T) {
	tr := &v1alpha1.Transformer{}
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
	tr := &v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		OciRepository: &v1alpha1.OciRepository{Name: "quay.io/org/app"},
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
	tr := &v1alpha1.Transformer{}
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
			tr := v1alpha1.NewVirtualTransformer(tt.image)

			if tr.APIVersion != v1alpha1.Group+"/"+v1alpha1.Version || tr.Kind != v1alpha1.KindTransformer {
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

// Without a name, nothing names the image.
func TestValidateNeedsImage(t *testing.T) {
	tr := &v1alpha1.Transformer{}

	_ = tr.Default()
	if err := tr.Validate(); err == nil || !strings.Contains(err.Error(), "ociRepository.name") {
		t.Errorf("Validate() = %v, want an ociRepository.name error", err)
	}
}
