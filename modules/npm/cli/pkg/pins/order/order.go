// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package order registers the order of the versions of npm packages, which are semantic
// ones, so a program that holds a floor to rises has it when it imports this package alone.
package order

import (
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

//nolint:gochecknoinits // an owner registers its order in init, as a database/sql driver does
func init() { marked.RegisterOrder(Package) }

// Package returns the name of the npm package pin is of, with its scope, and false for any
// other pin.
func Package(pin *marker.Pin) (name string, ok bool) { return pin.Npm() }
