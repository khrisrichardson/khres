// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"errors"
	"fmt"
	"regexp"

	"k8s.io/kube-openapi/pkg/validation/spec"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// urlPattern matches the repository URLs the transformer can list, as the Pattern marker on
// GitRepository.URL does.
var urlPattern = regexp.MustCompile(`^(https?|git|ssh|file)://.+$`)

// refTypeTag is the default reference type.
const refTypeTag = "tag"

// gvk is the group, version and kind of the Transformer.
var gvk = krm.GVK{Group: Group, Version: Version, Kind: KindTransformer}

// NewVirtualTransformer returns a Transformer for a repository URL discovered in a setter
// comment, tracking the newest SemVer tag.
func NewVirtualTransformer(url string) *Transformer {
	return krm.NewResource[Transformer](gvk, url)
}

// Default fills in every unset field of t: a tag reference to the repository named after the
// Transformer, a SemVer filter and policy (unless pinned to a name), and one catch-all target.
// It implements framework.Defaulter.
func (t *Transformer) Default() error {
	if t.Spec.GitRepository == nil {
		t.Spec.GitRepository = &GitRepository{}
	}

	repo := t.Spec.GitRepository
	if repo.URL == "" {
		repo.URL = t.Name
	}

	if repo.Ref == nil {
		repo.Ref = &GitRef{}
	}

	if repo.Ref.Type == "" {
		repo.Ref.Type = refTypeTag
	}

	// A pinned ref name bypasses the filter and policy.
	if repo.Ref.Name == "" {
		t.Spec.Filter, t.Spec.Policy = version.DefaultSemVer(
			t.Spec.Filter, t.Spec.Policy, version.SemVerExpr)
	}

	t.Spec.Policy.Default()
	t.Spec.Targets = krm.DefaultTargets(t.Spec.Targets)

	return nil
}

// Validate reports a Transformer with no repository URL or with an invalid filter or policy.
// It implements framework.Validator and holds the rules the schema cannot express.
func (t *Transformer) Validate() error {
	var errs []error
	// The schema checks a URL that is set; this checks the one Default took from the name.
	if t.Spec.GitRepository == nil || !urlPattern.MatchString(t.Spec.GitRepository.URL) {
		errs = append(errs, errors.New(
			"spec.gitRepository.url: must be an http, https, git, ssh or file URL, "+
				"set here or as the name"))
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
		krm.ErrNoSchema, "github.com/khrisrichardson/khres/modules/git/git/api")
}
