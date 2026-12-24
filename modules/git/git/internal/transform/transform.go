// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform resolves Git transformers and applies them to KRM resources.
package transform

import (
	"regexp"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/git/git/api"
	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/pkg/repository/url"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// gitSignaturePattern matches ${url} setter comments that point at a Git repository,
// capturing the URL with any monorepo subpath after ".git" (${https://host/repo.git/charts/foo}).
const gitSignaturePattern = `\$\{((?:git://|ssh://|https?://)[^?#:@}]+\.git(?:/[^?#:@}]+)?)` +
	`(?::[^}]+|@[^}]+|\?[^}]+)?\}`

// Option configures the Kind NewKind returns.
type Option func(*options)

// options are what Options set.
type options struct {
	hosts []string
}

// WithHosts discovers setters that name a repository on hosts in place of
// v1alpha1.Hosts; none means any host, and then no setter is checked for a form
// the transformer misreads. A test serves its repositories from a host of its
// own.
func WithHosts(hosts []string) Option {
	return func(o *options) { o.hosts = hosts }
}

// NewKind returns the Git transformer, discovering setters that name a
// repository on v1alpha1.Hosts unless WithHosts gives others.
func NewKind(opts ...Option) *ktransform.Kind {
	o := options{hosts: v1alpha1.Hosts}
	for _, opt := range opts {
		opt(&o)
	}

	hosts := o.hosts

	return &ktransform.Kind{
		APIVersion: v1alpha1.Group + "/" + v1alpha1.Version,
		CRD:        api.TransformerCRD,
		Hosts:      hosts,
		Signature:  regexp.MustCompile(gitSignaturePattern),
		Setter:     setterPattern(hosts),
		Form:       "${https://<host>/<owner>/<repo>.git}",
		Explicit: func(rl *framework.ResourceList, item *yaml.RNode, idx *krm.Index) (
			ktransform.Engine, bool,
		) {
			t := &v1alpha1.Transformer{}
			if !krm.LoadConfig(rl, item, api.TransformerCRD, t) {
				return nil, false
			}

			t.Spec.GitRepository.URL = url.NormalizeURL(t.Spec.GitRepository.URL)
			e := NewGitEngine(t, idx)
			e.Base.Setters = []string{t.Name}

			return e, true
		},
		Discovered: func(setterURL string, idx *krm.Index) (ktransform.Engine, string, error) {
			return newVirtualEngine(setterURL, url.NormalizeURL(setterURL), idx), setterURL, nil
		},
	}
}

// setterPattern matches a setter that names a Git repository (a path ending in ".git") on
// hosts without a URL scheme, as ${github.com/org/repo.git} or ${git@github.com:org/repo.git}
// do. Neither can be the URL of an explicit Transformer, which needs a scheme, so a setter in
// either form is never written. A form with a scheme is left alone even when
// gitSignaturePattern does not read it, since an explicit Transformer of that URL may.
func setterPattern(hosts []string) *regexp.Regexp {
	if len(hosts) == 0 {
		return nil
	}

	return regexp.MustCompile(`\$\{(?:[^/:@}]+@)?(?i:(?:www\.)?(?:` +
		ktransform.HostAlternation(hosts) + `))[/:][^}]*\.git(?:[/?:@#][^}]*)?\}`)
}

// newVirtualEngine builds an engine for a source discovered in a comment,
// where rawURL is the text found and u its normalized base URL.
func newVirtualEngine(rawURL, u string, idx *krm.Index) *GitEngine {
	vt := v1alpha1.NewVirtualTransformer(u)
	engine := NewGitEngine(vt, idx)
	engine.Base.Name = rawURL

	// It targets only the files where its setters were found.
	engine.Base.Selectors = nil

	// A subpath after the repository URL anchors the tag filter to that subpath,
	// e.g. "my-repo.git/charts/foo" only matches tags like "charts/foo/v1.0.0".
	if rawURL != u {
		subpath := strings.TrimPrefix(rawURL, u+"/")
		if subpath != "" {
			// The subpath is quoted, so the expression always compiles.
			engine.FilterRe = regexp.MustCompile(version.PrefixedSemVerExpr(subpath + "/"))
		}
	}

	return engine
}
