// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"maps"
	"net/url"
	"slices"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
)

// withRoots returns a context whose requests trust the root certificates p was given, each
// for its registry, or ctx when it was given none.
func (p *Pins) withRoots(ctx context.Context) (context.Context, error) {
	if p.RegistryCertificates == nil {
		return ctx, nil
	}

	trusted, err := roots.Read(ctx, treedirectory.Tree{Directory: p.RegistryCertificates})
	if err != nil {
		return nil, err
	}

	return roots.With(ctx, trusted), nil
}

// unusedRoots returns the hosts that ctx has roots for and that are none of registries, each
// true when it has images, nor issue the tokens of one that has. It asks a registry where its
// tokens are from only while a host is left.
func unusedRoots(ctx context.Context, registries map[string]bool) []string {
	trusted := roots.From(ctx)

	for registry := range registries {
		trusted.Of(registry)
	}

	for _, registry := range slices.Sorted(maps.Keys(registries)) {
		if registries[registry] && len(trusted.Unused()) > 0 {
			trusted.Of(tokenHost(ctx, registry))
		}
	}

	return trusted.Unused()
}

// tokenHost returns the host that registry, of images, says it takes tokens from, or nothing
// when it takes none or does not say.
func tokenHost(ctx context.Context, registry string) string {
	at, err := name.NewRegistry(registry)
	if err != nil {
		return ""
	}

	asks, err := transport.Ping(ctx, at, roots.Transport{})
	if err != nil {
		return ""
	}

	realm, err := url.Parse(asks.Parameters["realm"])
	if err != nil {
		return ""
	}

	return realm.Host
}
