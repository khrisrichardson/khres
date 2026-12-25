// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package all lists this module's generators as values, for what runs them without
// Dagger. One that needs Dagger is here too, and says what for.
package all

import (
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"

	"dagger/generate/engine"
	"dagger/generate/inventory"
	"dagger/generate/pins"
)

// Generators returns each generator.
func Generators() []*checks.Generator {
	return []*checks.Generator{
		engine.Generator,
		{Name: "generate/flags", Needs: "Dagger's Git, which gives it the source of a release"},
		{Name: "generate/installs", Needs: "Dagger's containers, which build the CLIs it scans"},
		inventory.Generator,
		pins.Generator,
		{Name: "generate/tools", Needs: "Dagger's containers, which tidy a new module"},
	}
}
