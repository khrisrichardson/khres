// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"errors"
	"fmt"

	"k8s.io/kube-openapi/pkg/validation/spec"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// gvk is the group, version and kind of the Transformer.
var gvk = krm.GVK{Group: Group, Version: Version, Kind: KindTransformer}

// NewVirtualTransformer returns a Transformer for a crate page URL discovered in a setter
// comment.
func NewVirtualTransformer(packageURL string) *Transformer {
	return krm.NewResource[Transformer](gvk, packageURL)
}

// Default fills in every unset field of t: the crate URL from the name, the crate name
// from the URL, the order of a policy, and one catch-all target. It sets no filter or
// policy. It implements framework.Defaulter.
func (t *Transformer) Default() error {
	if t.Spec.Crate == nil {
		t.Spec.Crate = &Crate{}
	}

	p := t.Spec.Crate
	if p.URL == "" {
		p.URL = t.Name
	}

	if p.Name == "" {
		if name, err := NameFromURL(p.URL); err == nil {
			p.Name = name
		}
	}

	t.Spec.Policy.Default()
	t.Spec.Targets = krm.DefaultTargets(t.Spec.Targets)

	return nil
}

// Validate reports a Transformer with no valid crate name, or an invalid filter or
// policy. It implements framework.Validator and holds the rules the schema cannot express.
func (t *Transformer) Validate() error {
	var errs []error

	p := t.Spec.Crate
	switch {
	case p == nil || p.Name == "":
		errs = append(errs, errors.New(
			"spec.crate.name: must be set, here or as the /crates/<name> path of the URL"))
	case !ValidName(p.Name):
		errs = append(errs, fmt.Errorf(
			"spec.crate.name: %q is not a valid crate name", p.Name))
	}

	errs = append(errs, version.ValidateSpec(t.Spec.Filter, t.Spec.Policy))

	return errors.Join(errs...)
}

// Schema returns the OpenAPI schema of the Transformer, parsed from its embedded CRD. It
// implements framework.ValidationSchemaProvider.
func (*Transformer) Schema() (*spec.Schema, error) {
	return krm.Schema(gvk, TransformerCRD)
}
