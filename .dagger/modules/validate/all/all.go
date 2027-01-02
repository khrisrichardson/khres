// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package all lists this module's checks as values, for what runs them without
// Dagger. A check whose body still names Dagger is not here yet.
package all

import (
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"

	"dagger/validate/documented"
	"dagger/validate/elsewhere"
	"dagger/validate/frameworks"
	"dagger/validate/layout"
	"dagger/validate/leaks"
	"dagger/validate/tool/modules"
)

// Commands is the check that a tool Dagger runs gives what the command port says.
var Commands = &checks.Check{
	Name:  "validate commands",
	Needs: "Dagger's containers, which it judges",
}

// Checks returns each check.
func Checks() []*checks.Check {
	return []*checks.Check{
		Commands, documented.Check, elsewhere.Check, frameworks.Check, layout.Check, leaks.Check,
		modules.Generated,
	}
}
