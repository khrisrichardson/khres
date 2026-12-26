// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/fetch"
)

// Engine is one source's engine, as Kind.Process drives it.
type Engine interface {
	fetch.DataCollector
	// Apply writes the resolved version into the resources the engine targets.
	Apply(items []*yaml.RNode) error
	// Results returns what Apply reported.
	Results() []*framework.Result
	// Target adds the resources of a file, by its path, for the engine to update.
	Target(path string)
}

// Kind describes one transformer to the batch processor every transformer shares.
type Kind struct {
	// APIVersion is the group/version of its Transformer resource.
	APIVersion string
	// CRD is the CustomResourceDefinition of its Transformer resource, which an
	// explicit Transformer is checked against. A Kind without it loads none.
	CRD string
	// Hosts are the hosts its setters may name, the one list of them.
	Hosts []string
	// Signature matches the setter form it reads, capturing the source URL.
	Signature *regexp.Regexp
	// Setter matches any setter that names one of its hosts, in whatever form, so
	// one that Signature does not read fails the run instead of being skipped: a
	// pin whose setter resolves to nothing looks current while it goes stale.
	Setter *regexp.Regexp
	// Form is the setter form it reads, which the errors about a setter in
	// another form, or one that names no source, tell the author to write.
	Form string
	// Explicit returns the engine of an explicit Transformer resource, which writes
	// the setters that name the resource; ok is false when the resource is invalid,
	// which krm.LoadConfig records as a result.
	Explicit func(rl *framework.ResourceList, item *yaml.RNode, idx *krm.Index) (e Engine, ok bool)
	// Discovered returns the engine of a source a setter names, with the source's
	// defaults, and the key that setters for the same source share it under. A
	// setter in the kind's form that names no source it can read fails the run:
	// skipped, its pin would go stale. Its error says only what is wrong with the
	// source, as a Transformer's validation does; the run's error adds the setter
	// and Form.
	Discovered func(setterURL string, idx *krm.Index) (e Engine, key string, err error)
}

// Process registers every Transformer of the kind in rl, explicit or discovered
// from setter comments, collects each source's versions concurrently, and applies
// each engine to the resources it targets. A setter binds to the Transformer it
// names: an explicit one by its resource name, or else the discovered one of the
// source it names, under that source's defaults. A source that could not be read,
// or a setter left unwritten, fails the run, since it would leave a stale pin
// looking current.
func (k *Kind) Process(ctx context.Context, rl *framework.ResourceList) error {
	if err := k.CheckSetters(rl.Items); err != nil {
		return err
	}

	idx := krm.NewIndex(rl.Items)
	named := map[string]Engine{}
	engines := k.explicit(rl, idx, named)

	found, err := k.discovered(rl.Items, idx, named)
	if err != nil {
		return err
	}

	engines = append(engines, found...)
	if len(engines) == 0 {
		return nil
	}

	collectors := make([]fetch.DataCollector, len(engines))
	for i, e := range engines {
		collectors[i] = e
	}

	if err := fetch.All(ctx, collectors); err != nil {
		return err
	}

	for _, e := range engines {
		if err := e.Apply(rl.Items); err != nil {
			return err
		}

		rl.Results = append(rl.Results, e.Results()...)
	}

	return nil
}

// namedIn returns the names of the explicit Transformers that item has a setter for,
// each setter bound as boundTo binds it. Such a setter is written wherever it is:
// an explicit Transformer's targets need not include its file.
func namedIn(item *yaml.RNode, named map[string]Engine) map[string]bool {
	found := map[string]bool{}
	if len(named) == 0 {
		return found
	}

	text, err := item.String()
	if err != nil {
		return found
	}

	for _, setter := range setters.Names(text) {
		if name, ok := boundTo(setter, named); ok {
			found[name] = true
		}
	}

	return found
}

// boundTo returns the explicit Transformer setter, the text between a setter's
// braces, names: the one whose name it is, alone or before a "?", ":" or "@" that
// selects part of its value, as ${https://example.com/org/repo.git} or
// ${https://example.com/org/repo.git?semver/minor} do. When several names fit,
// the longest is the setter's, so a Transformer named
// https://example.com/org/repo.git?next, a second policy for that repository,
// owns ${https://example.com/org/repo.git?next}, which the one named
// https://example.com/org/repo.git would otherwise read as its own with a "?next"
// selector.
func boundTo(setter string, named map[string]Engine) (string, bool) {
	best := ""

	for name := range named {
		rest, ok := strings.CutPrefix(setter, name)
		if ok && (rest == "" || strings.ContainsRune("?:@", rune(rest[0]))) && len(name) > len(best) {
			best = name
		}
	}

	return best, best != ""
}

// Claims reports whether the kind pins setter, as a setter's text names it: one
// in the form Signature reads that names one of its hosts, as discovery finds
// it, or one in any other form Setter matches, which CheckSetters rejects but
// which is still the kind's to fix.
func (k *Kind) Claims(setter string) bool {
	text := "${" + setter + "}"
	if k.Setter != nil && k.Setter.FindString(text) == text {
		return true
	}

	if k.Signature == nil || k.Signature.FindString(text) != text {
		return false
	}

	return NewDiscovery(k.Hosts, k.Signature).HostRegex.MatchString(setter)
}

// CheckSetters fails on every setter that names one of the kind's hosts in a form
// Signature does not read.
func (k *Kind) CheckSetters(items []*yaml.RNode) error {
	if k.Setter == nil {
		return nil
	}

	var errs []error

	for _, item := range items {
		text, err := item.String()
		if err != nil {
			return fmt.Errorf("serialize resource: %w", err)
		}

		for _, setter := range k.Setter.FindAllString(text, -1) {
			if k.Signature.FindString(setter) == setter {
				continue
			}

			errs = append(errs, fmt.Errorf(
				"%s: setter %s is in a form the transformer does not read; write %s",
				krm.Path(item), setter, k.Form))
		}
	}

	return errors.Join(errs...)
}

// explicit returns an engine for every valid Transformer of the kind in rl, in
// order, each recorded in named under its resource name.
func (k *Kind) explicit(
	rl *framework.ResourceList, idx *krm.Index, named map[string]Engine,
) []Engine {
	var engines []Engine

	for _, item := range rl.Items {
		meta, _ := item.GetMeta()
		if meta.APIVersion != k.APIVersion || meta.Kind != "Transformer" {
			continue
		}

		e, ok := k.Explicit(rl, item, idx)
		if !ok {
			continue
		}

		named[meta.Name] = e
		engines = append(engines, e)
	}

	return engines
}

// discovered targets each file's setters at their engine: the explicit Transformer
// a setter names, or the engine of the source it names, created and returned the
// first time a setter names that source.
func (k *Kind) discovered(
	items []*yaml.RNode, idx *krm.Index, named map[string]Engine,
) ([]Engine, error) {
	discovery := NewDiscovery(k.Hosts, k.Signature)
	discovery.Bound = func(setter string) bool {
		_, ok := boundTo(setter, named)

		return ok
	}
	sources := map[string]Engine{}

	var engines []Engine

	for _, item := range items {
		node := item.YNode()
		if node == nil {
			continue
		}

		path := krm.Path(item)
		for name := range namedIn(item, named) {
			named[name].Target(path)
		}

		for _, setterURL := range discovery.ScanAST(node) {
			e, key, err := k.Discovered(setterURL, idx)
			if err != nil {
				return nil, fmt.Errorf("%s: setter ${%s}: %w; write %s", path, setterURL, err, k.Form)
			}

			if known, exists := sources[key]; exists {
				e = known
			} else {
				sources[key] = e
				engines = append(engines, e)
			}

			e.Target(path)
		}
	}

	return engines, nil
}
