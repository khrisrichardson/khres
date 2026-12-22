// A module named for validating may hold a generator: a role is what a
// module declares, never its name.
package main

import (
	_ "dagger/importvet-validate/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

var importsFiles, rulesFiles = declaration.Files{}, declaration.Files{}

type ImportvetValidate struct{}

// Imports fails when an import breaks a rule.
// +check
func (*ImportvetValidate) Imports() error { return nil }

// Rules writes the rules.
// +generate
func (*ImportvetValidate) Rules() {}
