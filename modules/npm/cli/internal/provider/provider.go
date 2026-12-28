// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package provider reads npm package versions from the registry.
package provider

import (
	"context"
	"strings"
	"time"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/npm/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
)

// Metadata is one available version of an npm package.
type Metadata struct {
	Name    string
	Version string
	// Latest reports whether the package's latest dist-tag names this version.
	Latest bool
	// Published is when the version was published, the zero time when the
	// registry does not say.
	Published time.Time
}

// GetMetadata returns the setter values keyed by suffix; each key starts with its
// separator, and the caller prefixes it with the engine name.
func (m *Metadata) GetMetadata() map[string]string {
	return map[string]string{
		v1alpha1.SuffixName: m.Name,
	}
}

// Lister lists the versions of an npm package.
type Lister interface {
	List(ctx context.Context, p *v1alpha1.NpmPackage) ([]*Metadata, error)
}

// Registry lists versions from an npm registry over its HTTP API.
type Registry struct {
	registry.Registry
}

// List returns every version of package p the registry has not deprecated, marking the
// one its latest dist-tag names. For a package whose every version is deprecated, the
// error is a version.WithdrawnError with the message of the latest.
func (r *Registry) List(ctx context.Context, p *v1alpha1.NpmPackage) ([]*Metadata, error) {
	doc, err := r.Document(ctx, p.Name)
	if err != nil {
		return nil, err
	}

	latest := doc.DistTags["latest"]

	out := make([]*Metadata, 0, len(doc.Versions))
	for v, info := range doc.Versions {
		if info.Deprecated != "" {
			continue
		}

		out = append(out, &Metadata{
			Name: p.Name, Version: v, Latest: v == latest, Published: doc.Time[v],
		})
	}

	// Document fails for a package with no version, so these were all deprecated.
	if len(out) == 0 {
		detail := "every version is deprecated"
		// The message is the publisher's own text, which may span lines.
		message := strings.Join(strings.Fields(doc.Versions[latest].Deprecated), " ")
		if message != "" {
			detail += ": " + message
		}

		return nil, &version.WithdrawnError{Detail: detail}
	}

	return out, nil
}
