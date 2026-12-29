// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import "github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/crate"

const (
	// CrateHost is crate.Host.
	CrateHost = crate.Host
	// Index is crate.Index.
	Index = crate.Index
	// Downloads is crate.Downloads.
	Downloads = crate.Downloads
)

// Crate identifies a crate on crates.io.
type Crate struct {
	// URL is the crate's page, e.g. https://crates.io/crates/taplo-cli. It is also the
	// setter name, and gives Name when Name is empty. The default is the name of the
	// Transformer.
	// +optional
	URL string `json:"url,omitempty" yaml:"url,omitempty"`
	// Name is the crate name.
	// +optional
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}

// NameFromURL is crate.NameFromURL.
func NameFromURL(rawURL string) (string, error) { return crate.NameFromURL(rawURL) }

// ValidName is crate.ValidName.
func ValidName(name string) bool { return crate.ValidName(name) }

// IndexPath is crate.IndexPath.
func IndexPath(name string) string { return crate.IndexPath(name) }

// DownloadURL is crate.DownloadURL.
func DownloadURL(name, version string) string { return crate.DownloadURL(name, version) }

// IsSetter is crate.IsSetter.
func IsSetter(setter string) bool { return crate.IsSetter(setter) }
