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

// Index is the sparse index of crates.io, the one cargo reads.
const Index = "https://index.crates.io"

// Downloads is where crates.io serves each version of a crate, as a .crate file
// that IndexPath's line for the version gives the SHA-256 of.
const Downloads = "https://static.crates.io/crates"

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

// IndexPath is the path of a crate's file in a sparse index, as cargo computes it
// from the lower-cased name: 1/a, 2/ab, 3/a/abc, and ab/cd/abcd for longer names.
func IndexPath(name string) string {
	n := strings.ToLower(name)
	switch len(n) {
	case 0:
		return ""
	case 1, 2:
		return fmt.Sprintf("%d/%s", len(n), n)
	case 3:
		return "3/" + n[:1] + "/" + n
	default:
		return n[:2] + "/" + n[2:4] + "/" + n
	}
}

// DownloadURL is the address of the .crate file of version of the crate name.
func DownloadURL(name, version string) string {
	return Downloads + "/" + name + "/" + name + "-" + version + ".crate"
}

// IsSetter reports whether setter pins the version of a crate: a crate page on
// CrateHost, as NameFromURL reads it, with no ? suffix. A suffixed setter, as
// ?name or a ?semver/ part, pins only part of what the bare one does.
func IsSetter(setter string) bool {
	if strings.Contains(setter, "?") {
		return false
	}

	_, err := NameFromURL(setter)

	return err == nil
}
