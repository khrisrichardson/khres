// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package version holds the filter and policy API every Transformer shares,
// with its defaults and validation, and the status of the version it selects.
package version

// Order constants for selection policies.
const (
	OrderAsc  = "ASC"
	OrderDesc = "DESC"
)

// Filter narrows the candidate versions by exact match or regular expression; at most one of
// its fields is set.
type Filter struct {
	// Equals keeps the candidates whose name is exactly its value.
	// +optional
	Equals *Equals `json:"equals,omitempty" yaml:"equals,omitempty"`

	// RegExp keeps the candidates whose name matches its expression.
	// +optional
	RegExp *RegExp `json:"regexp,omitempty" yaml:"regexp,omitempty"`
}

// Equals matches candidates whose name is exactly Value.
type Equals struct {
	// Value is the one name kept.
	// +kubebuilder:validation:MinLength=1
	Value string `json:"value" yaml:"value"`
}

// RegExp matches candidates whose name matches the regular expression Expr.
type RegExp struct {
	// Expr is a Go regular expression. A SemVer policy builds the version from
	// its named groups major, minor, patch, prerelease and buildmetadata, or as
	// its template names them.
	// +kubebuilder:validation:MinLength=1
	Expr string `json:"expr" yaml:"expr"`
}

// Policy selects the winning version; at most one of its fields is set.
type Policy struct {
	// Alphabetical orders the candidates by name.
	// +optional
	Alphabetical *Alphabetical `json:"alphabetical,omitempty" yaml:"alphabetical,omitempty"`

	// Numerical orders the candidates by numeric value.
	// +optional
	Numerical *Numerical `json:"numerical,omitempty" yaml:"numerical,omitempty"`

	// SemVer orders the candidates by semantic version.
	// +optional
	SemVer *SemVer `json:"semver,omitempty" yaml:"semver,omitempty"`
}

// Alphabetical orders candidates by name, ascending or descending.
type Alphabetical struct {
	// Order is ASC or DESC; the default is DESC, the highest first.
	// +kubebuilder:validation:Enum=ASC;DESC
	// +optional
	Order string `json:"order,omitempty" yaml:"order,omitempty"`
}

// Numerical orders candidates by numeric value, ascending or descending.
type Numerical struct {
	// Order is ASC or DESC; the default is DESC, the highest first.
	// +kubebuilder:validation:Enum=ASC;DESC
	// +optional
	Order string `json:"order,omitempty" yaml:"order,omitempty"`
}

// SemVer orders candidates by semantic version within a constraint range.
type SemVer struct {
	// Constraints is the version range, e.g. "^1.2.0"; the default is "*".
	// +optional
	Constraints string `json:"constraints,omitempty" yaml:"constraints,omitempty"`

	// Template defines how to assemble the SemVer string from regex capture groups.
	// Example: "{{.major}}.{{.minor}}.{{.patch}}"
	// +optional
	Template string `json:"template,omitempty" yaml:"template,omitempty"`
}
