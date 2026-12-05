// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// CrateHost is the host of the crate pages a setter names.
const CrateHost = "crates.io"

// maxNameLength is the longest crate name crates.io accepts.
const maxNameLength = 64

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

// NameFromURL returns the crate name in a crates.io crate page URL.
func NameFromURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(u.Hostname(), CrateHost) {
		return "", fmt.Errorf("%s is not a crate page on %s", rawURL, CrateHost)
	}
	name, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/crates/")
	if !ok || name == "" || strings.Contains(name, "/") {
		return "", errors.New(rawURL + " has no /crates/<name> path")
	}
	return name, nil
}

// ValidName reports whether name is a valid crate name, as crates.io accepts it: ASCII
// letters, digits, - and _, starting with a letter, at most 64 characters.
func ValidName(name string) bool {
	if name == "" || len(name) > maxNameLength {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '-' || r == '_'):
		default:
			return false
		}
	}
	return true
}
