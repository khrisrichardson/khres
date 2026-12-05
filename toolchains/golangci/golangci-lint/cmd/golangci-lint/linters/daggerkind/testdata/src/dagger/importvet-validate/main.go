// A validate module with a generator.
package main

import (
	_ "dagger/importvet-validate/internal/dagger"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

var importsFiles, rulesFiles = workspace.Files{}, workspace.Files{}

type ImportvetValidate struct{}

// Imports fails when an import breaks a rule.
// +check
func (*ImportvetValidate) Imports() error { return nil }

// Rules writes the rules.
// +generate
func (*ImportvetValidate) Rules() {} // want `Rules is a generator: a validate module holds none`
