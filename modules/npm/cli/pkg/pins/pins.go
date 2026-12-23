// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version an npm package is pinned at is looked
// up, so a program that moves pins asks npm's registry when it imports this
// package.
package pins

import (
	"context"
	"errors"
	"fmt"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
)

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	apply.RegisterVersions("pkg:npm/", standing(&registry.Registry{}))
}

// standing returns what reads how a version of a package stands in from: one that
// was unpublished is not in it, and one that is deprecated says why.
func standing(from *registry.Registry) apply.ReadVersion {
	return func(ctx context.Context, name, version string) (apply.Standing, error) {
		doc, err := from.Document(ctx, name)
		if errors.Is(err, fetch.ErrNotFound) {
			return apply.Standing{Missing: "npm's registry has no such package"}, nil
		}

		if err != nil {
			return apply.Standing{}, err
		}

		published, ok := doc.Versions[version]

		switch {
		case !ok:
			return apply.Standing{Missing: "npm's registry does not list it"}, nil
		case published.Deprecated != "":
			return apply.Standing{
				Withdrawn: fmt.Sprintf("its publisher deprecated it, saying %q", published.Deprecated),
			}, nil
		}

		return apply.Standing{}, nil
	}
}
