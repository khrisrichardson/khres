// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package provider fetches upstream versions straight from the remote.
package provider

import (
	"context"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
)

// Lister lists the available versions of an APK package.
type Lister interface {
	List(ctx context.Context, cfg *v1alpha1.ApkRepository) ([]*ApkMetadata, error)
}
