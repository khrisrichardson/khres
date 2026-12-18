// Package hold stands in for the hold library.
package hold

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
)

func Changes(ctx context.Context, f declaration.Files, cs **core.Changeset, err *error) {}
