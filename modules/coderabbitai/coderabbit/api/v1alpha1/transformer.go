// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"errors"
	"fmt"

	"k8s.io/kube-openapi/pkg/validation/spec"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// gvk is the group, version and kind of the Transformer.
var gvk = krm.GVK{Group: Group, Version: Version, Kind: KindTransformer}

// NewVirtualTransformer returns a Transformer for a release URL discovered in a
// setter comment.
func NewVirtualTransformer(releaseURL string) *Transformer {
	return krm.NewResource[Transformer](gvk, releaseURL)
}

// Default fills in every unset field of t: the release URL from the name, the
// archive from the URL, the order of a policy, and one catch-all target. It sets
// no filter or policy. It implements framework.Defaulter.
func (t *Transformer) Default() error {
	if t.Spec.Release == nil {
		t.Spec.Release = &Release{}
	}

	r := t.Spec.Release
	if r.URL == "" {
		r.URL = t.Name
	}

	if r.Archive == "" {
		if archive, err := ParseURL(r.URL); err == nil {
			r.Archive = archive
		}
	}

	t.Spec.Policy.Default()
	t.Spec.Targets = krm.DefaultTargets(t.Spec.Targets)

	return nil
}

// Validate reports a Transformer with no valid archive, or an invalid filter or
// policy. It implements framework.Validator and holds the rules the schema
// cannot express.
func (t *Transformer) Validate() error {
	r := t.Spec.Release
	if r == nil {
		r = &Release{}
	}

	var errs []error
	if !ValidArchive(r.Archive) {
		errs = append(errs, fmt.Errorf("spec.release.archive: %q is not a file name; set it, "+
			"here or in the %s/latest/<archive> URL", r.Archive, Releases))
	}

	errs = append(errs, version.ValidateSpec(t.Spec.Filter, t.Spec.Policy))

	return errors.Join(errs...)
}

// Schema returns an error, so that framework.LoadFunctionConfig fails to load a Transformer
// rather than load it unchecked.
//
// Deprecated: load a Transformer with krm.Load or krm.LoadConfig, which take its
// CustomResourceDefinition, api.TransformerCRD.
func (*Transformer) Schema() (*spec.Schema, error) {
	return nil, fmt.Errorf("%w: TransformerCRD of %s",
		krm.ErrNoSchema, "github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/api")
}
