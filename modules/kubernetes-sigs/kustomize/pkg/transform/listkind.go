// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"regexp"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// Option configures the lister, of type L, that a list kind reads versions with.
type Option[L any] func(*L)

// WithLister reads versions with lister in place of the kind's own, such as a
// fake for a test.
func WithLister[L any](lister L) Option[L] {
	return func(l *L) { *l = lister }
}

// ListerOf returns the lister opts give, and def when none does.
func ListerOf[L any](def L, opts []Option[L]) L {
	for _, opt := range opts {
		opt(&def)
	}

	return def
}

// Transformer is *T, a Transformer resource whose engine is a ListEngine. Default
// and Validate are framework.Defaulter's and framework.Validator's: NewListKind
// holds a Transformer a setter names to the rules an explicit one is held to.
type Transformer[T any] interface {
	*T
	GetName() string
	Default() error
	Validate() error
}

// ListKind is what a transformer whose source is a list of versions supplies to
// NewListKind: its Kind without Explicit and Discovered, which NewListKind gives,
// how it builds a Transformer's engine, and the Transformer a setter names.
type ListKind[PT, M any] struct {
	// Kind is the transformer's Kind, whose Explicit and Discovered NewListKind sets.
	Kind

	// New returns the engine of Transformer t, which it fills in the defaults of,
	// targeting t's targets in idx.
	New func(t PT, idx *krm.Index) *ListEngine[M]
	// Virtual returns the Transformer of the source a setter names, named after
	// the setter's URL, before its defaults.
	Virtual func(setterURL string) PT
}

// NewListKind returns the Kind k describes. An explicit Transformer is loaded with
// krm.LoadConfig, checked against k.CRD, and its engine writes the setters that
// name the resource. A source a setter names gets the engine of k.Virtual's
// Transformer, defaulted and validated as an explicit one is, which targets only
// the files its setters are found in. The setters with the same URL share it: the
// URL is the setter's name, which the engine writes, so it is the key.
func NewListKind[T any, PT Transformer[T], M any](k ListKind[PT, M]) *Kind {
	kind := k.Kind
	kind.Explicit = func(rl *framework.ResourceList, item *yaml.RNode, idx *krm.Index) (
		Engine, bool,
	) {
		t := PT(new(T))
		if !krm.LoadConfig(rl, item, kind.CRD, t) {
			return nil, false
		}

		e := k.New(t, idx)
		// A setter may name the Transformer resource instead of its source.
		e.Base.Setters = []string{t.GetName()}

		return e, true
	}
	kind.Discovered = func(setterURL string, idx *krm.Index) (Engine, string, error) {
		t := k.Virtual(setterURL)
		if err := t.Default(); err != nil {
			return nil, "", err
		}

		if err := t.Validate(); err != nil {
			return nil, "", err
		}

		e := k.New(t, idx)
		// It targets only the files where its setters were found.
		e.Base.Selectors = nil

		return e, setterURL, nil
	}

	return &kind
}

// HostSetter returns an expression that matches any setter that names a path on
// one of hosts, with an http or https scheme or none, as ${https://host/a} and
// ${host/a} do: a Kind's Setter for a transformer whose sources are paths on its
// hosts.
func HostSetter(hosts []string) *regexp.Regexp {
	return regexp.MustCompile(`\$\{(?:https?://)?(?:` + HostAlternation(hosts) + `)/[^}]*\}`)
}
