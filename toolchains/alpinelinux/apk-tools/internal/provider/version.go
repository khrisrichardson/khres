// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import "github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"

// ApkMetadata is one available version of an APK package, with the repository it came from.
type ApkMetadata struct {
	Version string
	Arch    string
	Branch  string
	Name    string
	Repo    string
}

// GetMetadata returns the setter values keyed by suffix; each key starts with its
// separator, and the caller prefixes it with the engine name.
func (m *ApkMetadata) GetMetadata() map[string]string {
	return map[string]string{
		v1alpha1.SuffixArch:    m.Arch,
		v1alpha1.SuffixBranch:  m.Branch,
		v1alpha1.SuffixName:    m.Name,
		v1alpha1.SuffixRepo:    m.Repo,
		v1alpha1.SuffixVersion: m.Version,
	}
}
