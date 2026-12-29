// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"

	"dagger/pins/updates"
)

// A requirement is looked up unless a directory replaces it, dagger.toml names its release
// or the workspace keeps it private.
func TestRequirementPins(t *testing.T) {
	rules := &policy.Policy{Env: policy.Env{GoPrivate: "example.com/team"}}

	for _, c := range []struct {
		of                 requirements.Requirement
		follows, elsewhere string
	}{
		{of: requirements.Requirement{Module: "example.com/other"}},
		{
			of:        requirements.Requirement{Module: "example.com/team/lib"},
			elsewhere: updates.IsPrivate,
		},
		{of: requirements.Requirement{Module: daggerSDK}, follows: declaration.Config},
		{
			of:      requirements.Requirement{Module: "example.com/team/here", Replaced: true},
			follows: "go.mod",
		},
	} {
		if c.of.Replaced {
			c.of.File = c.follows
		}

		c.of.Purl = "pkg:golang/" + strings.ToLower(c.of.Module)

		got := requirementPins([]requirements.Requirement{c.of}, true, rules)[0]
		if got.Module != c.of.Module || got.Follows != c.follows || got.Elsewhere != c.elsewhere {
			t.Errorf("%s: %+v; want it to follow %q and wait for %q",
				c.of.Module, got, c.follows, c.elsewhere)
		}
	}
}
