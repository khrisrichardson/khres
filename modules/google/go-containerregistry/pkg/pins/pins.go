// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the build date of an image that a pin moves to is read,
// so a program that moves pins asks the image's registry when it imports this package.
package pins

import (
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/created"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() { apply.RegisterBuildDates(created.At) }
