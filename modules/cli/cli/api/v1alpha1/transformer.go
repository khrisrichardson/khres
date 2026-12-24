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

// NewVirtualTransformer returns a Transformer for a release download URL discovered in a
// setter comment.
func NewVirtualTransformer(releaseURL string) *Transformer {
	return krm.NewResource[Transformer](gvk, releaseURL)
}

// Default fills in every unset field of t: the release URL from the name, the owner,
// repository and asset from the URL, the order of a policy, and one catch-all target. It
// sets no filter or policy. It implements framework.Defaulter.
func (t *Transformer) Default() error {
	if t.Spec.GitHubRelease == nil {
		t.Spec.GitHubRelease = &GitHubRelease{}
	}

	r := t.Spec.GitHubRelease
	if r.URL == "" {
		r.URL = t.Name
	}

	if r.Owner == "" || r.Repo == "" || r.Asset == "" {
		if owner, repo, asset, err := ParseURL(r.URL); err == nil {
			if r.Owner == "" {
				r.Owner = owner
			}

			if r.Repo == "" {
				r.Repo = repo
			}

			if r.Asset == "" {
				r.Asset = asset
			}
		}
	}

	t.Spec.Policy.Default()
	t.Spec.Targets = krm.DefaultTargets(t.Spec.Targets)

	return nil
}

// Validate reports a Transformer with no valid owner, repository or asset, or an invalid
// filter or policy. It implements framework.Validator and holds the rules the schema
// cannot express.
func (t *Transformer) Validate() error {
	var errs []error

	r := t.Spec.GitHubRelease
	if r == nil {
		r = &GitHubRelease{}
	}

	const fromURL = ", here or in the /<owner>/<repo>/releases/latest/download/<asset> URL"
	if !ValidOwner(r.Owner) {
		errs = append(errs, fmt.Errorf(
			"spec.githubRelease.owner: %q is not a valid GitHub owner; set it%s", r.Owner, fromURL))
	}

	if !ValidRepo(r.Repo) {
		errs = append(errs, fmt.Errorf(
			"spec.githubRelease.repo: %q is not a valid GitHub repository; set it%s", r.Repo, fromURL))
	}

	if !ValidAsset(r.Asset) {
		errs = append(errs, fmt.Errorf(
			"spec.githubRelease.asset: %q is not a file name pattern; set it%s", r.Asset, fromURL))
	}

	errs = append(errs, version.ValidateSpec(t.Spec.Filter, t.Spec.Policy))
	if f := t.Spec.Follows; f != nil && (f.GitRef == "" || f.File == "" || f.Key == "") {
		errs = append(errs, errors.New("spec.follows: set gitRef, file and key"))
	}

	return errors.Join(errs...)
}

// Schema returns an error, so that framework.LoadFunctionConfig fails to load a Transformer
// rather than load it unchecked.
//
// Deprecated: load a Transformer with krm.Load or krm.LoadConfig, which take its
// CustomResourceDefinition, api.TransformerCRD.
func (*Transformer) Schema() (*spec.Schema, error) {
	return nil, fmt.Errorf("%w: TransformerCRD of %s",
		krm.ErrNoSchema, "github.com/khrisrichardson/khres/modules/cli/cli/api")
}
