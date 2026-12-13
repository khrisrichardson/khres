// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"net/url"
	"strings"
)

// ApkRepository identifies an Alpine Linux or Wolfi package and the repository to
// read it from.
type ApkRepository struct {
	// URL is the repository URL, e.g.
	// https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=git; its branch,
	// repo, name and arch query parameters fill those fields when they are empty. It is also the
	// setter name. The default is the name of the Transformer.
	// +optional
	URL string `json:"url,omitempty" yaml:"url,omitempty"`

	// Branch is the Alpine Linux release branch, e.g. "v3.23" or "edge". With Repo, it
	// selects the repository, and an Alpine package needs both. Wolfi, at
	// https://packages.wolfi.dev/os, has neither.
	// +optional
	Branch string `json:"branch,omitempty" yaml:"branch,omitempty"`

	// Repo is the repository section, e.g. "main", "community" or "testing".
	// +optional
	Repo string `json:"repo,omitempty" yaml:"repo,omitempty"`

	// Name is the package name.
	// +optional
	Name string `json:"name,omitempty" yaml:"name,omitempty"`

	// Arch is the architecture whose index is read, which the ?arch setter reports; the
	// default is x86_64.
	// +optional
	Arch string `json:"arch,omitempty" yaml:"arch,omitempty"`
}

// WolfiHost serves Wolfi's packages.
const WolfiHost = "packages.wolfi.dev"

// IsWolfi reports whether r's URL names a Wolfi package, on WolfiHost.
func IsWolfi(r *ApkRepository) bool {
	u, err := url.Parse(r.URL)

	return err == nil && strings.EqualFold(u.Hostname(), WolfiHost)
}
