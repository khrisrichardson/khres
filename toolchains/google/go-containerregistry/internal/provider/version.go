// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import "github.com/khrisrichardson/khres/toolchains/google/go-containerregistry/api/v1alpha1"

// OciMetadata is one image tag with its digest and image name, and the
// annotations of the manifest the digest names when a setter reads one.
// It implements version.MetadataProvider so ApplySetters can emit
// digest-qualified setters alongside the tag setter.
type OciMetadata struct {
	Tag         string
	Digest      string
	Name        string
	Annotations map[string]string
}

// GetMetadata returns setter suffixes mapped to values.
// Each key starts with its separator, so ApplySetters can append it to the engine
// name, as in "gcr.io/distroless/base?name:tag@digest":
//
//	name@digest        → sha256:...
//	name:tag           → 0.10.2
//	name:tag@digest    → 0.10.2@sha256:...
//	name?name          → full image name (registry/repo)
//	name?name:tag      → registry/repo:tag
//	name?name@digest   → registry/repo@sha256:...
//	name?name:tag@digest → registry/repo:tag@sha256:...
//	name?annotation/<key> → the manifest's annotation <key>
func (o *OciMetadata) GetMetadata() map[string]string {
	metadata := map[string]string{
		v1alpha1.SuffixDigest:        o.Digest,
		v1alpha1.SuffixTag:           o.Tag,
		v1alpha1.SuffixTagDigest:     o.Tag + "@" + o.Digest,
		v1alpha1.SuffixName:          o.Name,
		v1alpha1.SuffixNameTag:       o.Name + ":" + o.Tag,
		v1alpha1.SuffixNameDigest:    o.Name + "@" + o.Digest,
		v1alpha1.SuffixNameTagDigest: o.Name + ":" + o.Tag + "@" + o.Digest,
	}
	for key, value := range o.Annotations {
		metadata[v1alpha1.SuffixAnnotation+key] = value
	}

	return metadata
}
