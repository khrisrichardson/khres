// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package lock

import (
	"cmp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"
)

// registries are where the packages of a lock are installed from when it does not say.
type registries struct {
	// stated is the update policy, which names the mirrors of npm's own registry.
	stated *policy.Policy
	// all is the registry set for every package, and scoped those set for the packages of a
	// scope, by the scope with its @. One is "" when none is set.
	all    string
	scoped map[string]string
	// unknown are those set for a scope with one of npm's ${variables} in its name, which
	// may be any.
	unknown []string
}

// read takes the registries that contents, an .npmrc, sets, as npm reads it. It takes nothing
// else from it, and says nothing of it, since the file can hold a token.
func (r *registries) read(contents string) {
	r.scoped = map[string]string{}

	for key, value := range settings.Read(contents) {
		switch scope, isScoped := strings.CutSuffix(key, ":registry"); {
		case isScoped && strings.Contains(scope, "${"):
			r.unknown = append(r.unknown, value)
		case isScoped:
			r.scoped[scope] = value
		case key == "registry":
			r.all = value
		}
	}
}

// npm reports whether the package name that a lock resolves from resolved, or from nowhere
// it says when that is empty, is from npm's own registry or a mirror of it.
func (r *registries) npm(name, resolved string) bool {
	if resolved != "" && !policy.IsAt(resolved, hosts.Npm) {
		return r.mirrored(resolved)
	}

	scope, _, _ := strings.Cut(name, "/")

	set := r.scoped[scope]
	if set == "" && strings.HasPrefix(scope, "@") &&
		slices.ContainsFunc(r.unknown, func(address string) bool { return !r.mirrored(address) }) {
		return false
	}

	set = cmp.Or(set, r.all)

	return set == "" || r.mirrored(set)
}

// mirrored reports whether address is npm's own registry or a mirror of it.
func (r *registries) mirrored(address string) bool {
	return policy.IsAt(address, hosts.Npm) || r.stated.Mirrored(address, hosts.Npm)
}
