// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version

import "github.com/Masterminds/semver/v3"

// MetadataProvider is implemented by protocol-specific types that contribute extra setters.
type MetadataProvider interface {
	// GetMetadata returns setter name suffixes mapped to values, e.g. "?ref/hash/short" to
	// "a1b2c3d".
	GetMetadata() map[string]string
}

// Version is a candidate or a selected result of version selection.
// T is the protocol-specific carrier (e.g., *plumbing.Reference or string).
type Version[T any] struct {
	// Value is the string written into YAML, e.g. "v1.2.3".
	Value string `json:"value" yaml:"value"`

	// SemVer is the parsed version used for constraints and sorting; nil when Value is not a
	// semantic version.
	SemVer *semver.Version `json:"-" yaml:"-"`

	// Data is the underlying protocol-specific object.
	Data T `json:"-" yaml:"-"`
}
