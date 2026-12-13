// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// PackageHost is the host of the npm package pages a setter names.
const PackageHost = "www.npmjs.com"

// NpmPackage identifies an npm package.
type NpmPackage struct {
	// URL is the package's page, e.g. https://www.npmjs.com/package/markdownlint-cli2 or
	// https://www.npmjs.com/package/@scope/name. It is also the setter name, and gives
	// Name when Name is empty. The default is the name of the Transformer.
	// +optional
	URL string `json:"url,omitempty" yaml:"url,omitempty"`

	// Name is the package name, scoped or not.
	// +optional
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}

// NameFromURL returns the package name in an npm package page URL.
func NameFromURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	if !strings.EqualFold(u.Hostname(), PackageHost) {
		return "", fmt.Errorf("%s is not an npm package page on %s", rawURL, PackageHost)
	}

	name, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/package/")
	if !ok || name == "" {
		return "", errors.New(rawURL + " has no /package/<name> path")
	}

	return name, nil
}

// ValidName reports whether name is a valid npm package name: a lower-case name,
// optionally under an @scope.
func ValidName(name string) bool {
	scope, rest, scoped := strings.Cut(name, "/")
	if scoped {
		if !strings.HasPrefix(scope, "@") || len(scope) < 2 || !validPart(scope[1:]) {
			return false
		}

		name = rest
	}

	return validPart(name) && len(name) <= 214
}

func validPart(s string) bool {
	if s == "" || s[0] == '.' || s[0] == '_' {
		return false
	}

	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.', r == '_', r == '~':
		default:
			return false
		}
	}

	return true
}
