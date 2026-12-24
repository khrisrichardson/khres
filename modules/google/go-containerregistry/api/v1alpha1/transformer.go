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

// NewVirtualTransformer returns the Transformer of an OCI image a setter comment names. It
// caps the image's tags at no Git tag: the repository an image is built from is not
// its path, so only an explicit gitRef names one.
func NewVirtualTransformer(image string) *Transformer {
	return krm.NewResource[Transformer](gvk, image)
}

// Default fills in every unset field of t: the image named after the Transformer, a SemVer
// filter and policy, and one catch-all target. It implements framework.Defaulter.
func (t *Transformer) Default() error {
	if t.Spec.OciRepository == nil {
		t.Spec.OciRepository = &OciRepository{}
	}

	if t.Spec.OciRepository.Name == "" {
		t.Spec.OciRepository.Name = t.Name
	}
	// Only a full major.minor.patch tag is a candidate by default.
	t.Spec.Filter, t.Spec.Policy = version.DefaultSemVer(
		t.Spec.Filter, t.Spec.Policy, version.FullSemVerExpr)
	t.Spec.Targets = krm.DefaultTargets(t.Spec.Targets)

	return nil
}

// Validate reports a Transformer with no image or with an invalid filter or policy. It
// implements framework.Validator and holds the rules the schema cannot express.
func (t *Transformer) Validate() error {
	var errs []error
	if t.Spec.OciRepository == nil || t.Spec.OciRepository.Name == "" {
		errs = append(errs, errors.New("spec.ociRepository.name: must be set, or the name"))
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
		krm.ErrNoSchema, "github.com/khrisrichardson/khres/modules/google/go-containerregistry/api")
}
