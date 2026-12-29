// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import "github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit/pkg/archive"

const (
	// ReleaseHost is archive.Host.
	ReleaseHost = archive.Host
	// Releases is archive.Releases.
	Releases = archive.Releases
	// SuffixTag is archive.SuffixTag.
	SuffixTag = archive.SuffixTag
	// SuffixDigest is archive.SuffixDigest.
	SuffixDigest = archive.SuffixDigest
)

var (
	// TagSuffixes are archive.TagSuffixes.
	TagSuffixes = archive.TagSuffixes
	// ContentSuffixes are archive.ContentSuffixes.
	ContentSuffixes = archive.ContentSuffixes
)

// Release identifies one archive of the CodeRabbit CLI's releases.
type Release struct {
	// URL names the archive of the latest release, e.g.
	// https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip. It is
	// also the setter name, and gives Archive when it is empty. The default is
	// the name of the Transformer.
	// +optional
	URL string `json:"url,omitempty" yaml:"url,omitempty"`

	// Archive is the file name of the archive, such as coderabbit-linux-x64.zip.
	// +optional
	Archive string `json:"archive,omitempty" yaml:"archive,omitempty"`
}

// ParseURL is archive.ParseURL.
func ParseURL(rawURL string) (name string, err error) { return archive.ParseURL(rawURL) }

// ValidArchive is archive.ValidName.
func ValidArchive(name string) bool { return archive.ValidName(name) }
