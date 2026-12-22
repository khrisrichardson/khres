// A module named for transforming may hold a check: a role is what a module
// declares, never its name.
package main

import (
	_ "dagger/talos-transform/internal/dagger"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

var renderFiles = declaration.Files{}

type TalosTransform struct{}

// Render fails.
// +check
func (*TalosTransform) Render() error { return nil }
