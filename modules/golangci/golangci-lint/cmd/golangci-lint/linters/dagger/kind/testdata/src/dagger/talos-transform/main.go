// A transform module with a check.
package main

import (
	_ "dagger/talos-transform/internal/dagger"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
)

var renderFiles = declaration.Files{}

type TalosTransform struct{}

// Render fails.
// +check
func (*TalosTransform) Render() error { return nil } // want `Render is a check: a transform module holds none`
