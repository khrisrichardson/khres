// Package declared stands in for the declared library.
package declared

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

func Hold(ctx context.Context, f workspace.Files, cs **core.Changeset, err *error) {}
