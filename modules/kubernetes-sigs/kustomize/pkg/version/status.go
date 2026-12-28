// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version

// Status holds the candidates and the outcome of a version resolution.
type Status[T any] struct {
	// Resolved is the version selected within the constraints and applied.
	Resolved *Version[T] `json:"resolved,omitempty" yaml:"resolved,omitempty"`

	// Latest is the highest version found, whatever the constraints; it is informational.
	Latest *Version[T] `json:"latest,omitempty" yaml:"latest,omitempty"`

	// Candidates are the versions fetched from the provider; they are not serialized.
	Candidates []T `json:"-" yaml:"-"`

	// Held is set when no selectable version is known to have been published by the
	// release-age floor's cutoff, or the source's update rule allows none, or its
	// publisher withdrew every version, so the pins stay as they are and Resolved is nil.
	Held bool `json:"held,omitempty" yaml:"held,omitempty"`
}
