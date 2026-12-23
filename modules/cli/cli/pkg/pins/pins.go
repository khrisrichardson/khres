// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the pins of a GitHub release's files are looked
// up, so a program that moves pins reads them when it imports this package.
package pins

import (
	"context"
	"net/http"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	apply.RegisterReleaseFiles(func(
		ctx context.Context, file apply.ReleaseFile, token string,
	) (apply.Sums, bool, error) {
		return sums(ctx, nil, file, token)
	})
}

// sums returns the digests of file, which it reads with client, or the default
// one when it is nil, and its release with token.
func sums(
	ctx context.Context, client *http.Client, file apply.ReleaseFile, token string,
) (apply.Sums, bool, error) {
	read, ok, err := releases.Sum(ctx, client, file.Repository, file.Tag, file.Name, token)
	if err != nil || !ok {
		return apply.Sums{}, false, err
	}

	out := apply.Sums{Digest: read.Digest}
	for _, l := range read.Listed {
		out.Listed = append(out.Listed, apply.Listed(l))
	}

	return out, true, nil
}
