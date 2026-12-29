// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the archives of the CodeRabbit CLI's releases are
// looked up and dated, so a program that moves pins reads them when it imports this package.
package pins

import (
	"context"
	"time"

	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/internal/provider"
	"github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/pkg/archive"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() {
	apply.RegisterArchives(archive.Host, sums(&provider.HTTP{}))
	apply.RegisterArchiveDates(archive.Host, dates(&provider.HTTP{}))
}

// sums returns what reads the digests of an archive at a version from where from
// reads releases.
func sums(from *provider.HTTP) apply.ReadArchive {
	return func(ctx context.Context, address, version string) (apply.Sums, bool, error) {
		name, err := archive.ParseURL(address)
		if err != nil {
			return apply.Sums{}, false, err
		}

		digest, recorded, ok, err := from.Sum(ctx, version, name)
		if err != nil || !ok {
			return apply.Sums{}, false, err
		}

		return apply.Sums{
			Digest: digest, Listed: []apply.Listed{{By: "SHA256SUMS", Digest: recorded}},
		}, true, nil
	}
}

// dates returns what says when an archive was published at a version, from where from
// reads releases.
func dates(from *provider.HTTP) apply.ReadArchiveDate {
	return func(ctx context.Context, address, version string) (time.Time, error) {
		name, err := archive.ParseURL(address)
		if err != nil {
			return time.Time{}, err
		}

		return from.PublishedAt(ctx, version, name)
	}
}
