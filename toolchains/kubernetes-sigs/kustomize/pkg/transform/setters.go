// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform resolves the version a transformer pins and writes it
// through setters and field paths, finding setters only on an allowlist of
// hosts.
package transform

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kptdev/krm-functions-catalog/functions/go/apply-setters/applysetters"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// ApplySetters applies the resolved version to the setter comments of targets and returns the
// nodes whose content changed.
func (e *BaseEngine[T]) ApplySetters(targets, _ []*yaml.RNode) ([]*yaml.RNode, error) {
	if e.Status == nil || e.Status.Resolved == nil {
		return nil, nil
	}

	res := e.Status.Resolved

	winner := res.Value
	if e.ValueFn != nil {
		winner = e.ValueFn(res.Data)
	}

	var setters []applysetters.Setter
	for _, name := range e.setterNames() {
		setters = append(setters, settersFor(name, winner, res)...)
	}

	var changed []*yaml.RNode

	as := applysetters.ApplySetters{Setters: setters}

	for _, node := range targets {
		// Compare the serialized YAML before and after to detect a change.
		original := node.MustString()

		pinned := pinnedScalars(node)
		if e.keeps(pinned) {
			continue
		}

		_, err := as.Filter([]*yaml.RNode{node})
		if err != nil {
			return nil, fmt.Errorf("failed to apply setter to node: %w", err)
		}

		if err := e.movedTag(pinned); err != nil {
			return nil, err
		}

		if strings.TrimSpace(node.MustString()) != strings.TrimSpace(original) {
			changed = append(changed, node)
		}
	}

	return changed, nil
}

// settersFor returns the setters named name: the value itself, the SemVer parts of res when it
// parsed as SemVer, and the protocol metadata of its Data.
func settersFor[T any](name, value string, res *version.Version[T]) []applysetters.Setter {
	setters := []applysetters.Setter{{Name: name, Value: value}}

	if sv := res.SemVer; sv != nil {
		major := strconv.FormatUint(sv.Major(), 10)
		minor := strconv.FormatUint(sv.Minor(), 10)
		patch := strconv.FormatUint(sv.Patch(), 10)
		setters = append(setters,
			applysetters.Setter{Name: name + "?semver/major", Value: major},
			applysetters.Setter{Name: name + "?semver/major.minor", Value: major + "." + minor},
			applysetters.Setter{
				Name: name + "?semver/major.minor.patch", Value: major + "." + minor + "." + patch,
			},
			applysetters.Setter{Name: name + "?semver/minor", Value: minor},
			applysetters.Setter{Name: name + "?semver/patch", Value: patch},
			applysetters.Setter{Name: name + "?semver/prerelease", Value: sv.Prerelease()},
			applysetters.Setter{Name: name + "?semver/metadata", Value: sv.Metadata()},
			applysetters.Setter{Name: name + "?semver/original", Value: sv.Original()},
			applysetters.Setter{Name: name + "?semver/string", Value: sv.String()},
		)
	}

	// Protocol metadata such as the Git SHA or OCI digest. Each GetMetadata key starts with its
	// separator ("?ref/hash/short", ":tag", "@digest"), so it is appended to the name as is.
	if provider, ok := any(res.Data).(version.MetadataProvider); ok {
		for suffix, val := range provider.GetMetadata() {
			setters = append(setters, applysetters.Setter{Name: name + suffix, Value: val})
		}
	}

	return setters
}
