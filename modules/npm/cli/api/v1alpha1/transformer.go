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

// NewVirtualTransformer returns a Transformer for a package page URL discovered in a setter
// comment.
func NewVirtualTransformer(packageURL string) *Transformer {
	return krm.NewResource[Transformer](gvk, packageURL)
}

// Default fills in every unset field of t: the package URL from the name, the package name
// from the URL, the order of a policy, and one catch-all target. It sets no filter or
// policy. It implements framework.Defaulter.
func (t *Transformer) Default() error {
	if t.Spec.NpmPackage == nil {
		t.Spec.NpmPackage = &NpmPackage{}
	}

	p := t.Spec.NpmPackage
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

// Validate reports a Transformer with no valid package name, or an invalid filter or
// policy. It implements framework.Validator and holds the rules the schema cannot express.
func (t *Transformer) Validate() error {
	var errs []error

	p := t.Spec.NpmPackage
	switch {
	case p == nil || p.Name == "":
		errs = append(errs, errors.New(
			"spec.npmPackage.name: must be set, here or as the /package/<name> path of the URL"))
	case !ValidName(p.Name):
		errs = append(errs, fmt.Errorf(
			"spec.npmPackage.name: %q is not a valid npm package name", p.Name))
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
		krm.ErrNoSchema, "github.com/khrisrichardson/khres/modules/npm/cli/api")
}
