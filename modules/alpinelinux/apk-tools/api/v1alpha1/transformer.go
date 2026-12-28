// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"k8s.io/kube-openapi/pkg/validation/spec"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// gvk is the group, version and kind of the Transformer.
var gvk = krm.GVK{Group: Group, Version: Version, Kind: KindTransformer}

// defaultArch is the default architecture.
const defaultArch = "x86_64"

// NewVirtualTransformer returns a Transformer for a repository URL discovered in a setter
// comment.
func NewVirtualTransformer(apkURL string) *Transformer {
	return krm.NewResource[Transformer](gvk, apkURL)
}

// Default fills in every unset field of t: the repository URL from the name, the branch, repo,
// package name and architecture from the URL's query, architecture x86_64 when neither gives
// one, and one catch-all target.
// It sets no filter. It implements framework.Defaulter.
func (t *Transformer) Default() error {
	if t.Spec.ApkRepository == nil {
		t.Spec.ApkRepository = &ApkRepository{}
	}

	r := t.Spec.ApkRepository
	if r.URL == "" {
		r.URL = t.Name
	}

	if q, err := query(r.URL); err == nil {
		r.Branch = cmp.Or(r.Branch, q.Get("branch"))
		r.Repo = cmp.Or(r.Repo, q.Get("repo"))
		r.Name = cmp.Or(r.Name, q.Get("name"))
		r.Arch = cmp.Or(r.Arch, q.Get("arch"))
	}

	r.Arch = cmp.Or(r.Arch, defaultArch)
	t.Spec.Targets = krm.DefaultTargets(t.Spec.Targets)

	return nil
}

// Validate reports a Transformer with no package name, a branch without a repo or the
// reverse, an invalid filter, or any policy. It implements framework.Validator and holds
// the rules the schema cannot express.
func (t *Transformer) Validate() error {
	var errs []error

	r := t.Spec.ApkRepository
	if r == nil || r.Name == "" {
		errs = append(errs, errors.New(
			"spec.apkRepository.name: must be set, here or as the name query parameter"))
	}

	switch {
	case r == nil:
	case IsWolfi(r) && (r.Branch != "" || r.Repo != ""):
		errs = append(errs, errors.New(
			"spec.apkRepository: Wolfi has one rolling repository, so neither branch nor repo applies"))
	case !IsWolfi(r) && (r.Branch == "" || r.Repo == ""):
		// No fallback to the repositories of the image the function runs in:
		// the pin alone decides where its versions come from.
		errs = append(errs, errors.New(
			"spec.apkRepository: an Alpine package needs a branch and a repo"))
	}

	if t.Spec.Policy != nil {
		errs = append(errs, errors.New(
			"spec.policy: must be unset, since no policy orders apk versions as apk does; "+
				"narrow them with spec.filter or spec.gitRef"))
	}

	errs = append(errs, version.ValidateSpec(t.Spec.Filter, nil))

	return errors.Join(errs...)
}

// Schema returns an error, so that framework.LoadFunctionConfig fails to load a Transformer
// rather than load it unchecked.
//
// Deprecated: load a Transformer with krm.Load or krm.LoadConfig, which take its
// CustomResourceDefinition, api.TransformerCRD.
func (*Transformer) Schema() (*spec.Schema, error) {
	return nil, fmt.Errorf("%w: TransformerCRD of %s",
		krm.ErrNoSchema, "github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api")
}

// query parses the query of an apk repository URL. A "+" is part of a package name,
// as in libstdc++, not an encoded space, so it is kept.
func query(rawURL string) (url.Values, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}

	values, err := url.ParseQuery(strings.ReplaceAll(u.RawQuery, "+", "%2B"))
	if err != nil {
		return nil, fmt.Errorf("read the query %q: %w", u.RawQuery, err)
	}

	return values, nil
}
