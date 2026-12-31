// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package login

import (
	"fmt"
	"net/http"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
)

// Transport sends what is asked about Registry, a host such as ghcr.io, as roots.Transport
// does. When Keychain has a login to Registry, one that With gave the request's context or else
// this machine's own, it sends nothing in the clear, neither there nor to the server that
// Registry takes tokens from.
//
// go-containerregistry asks a registry on this host or at a private address by http too, when
// https fails or is slow, and logs in to whichever answers first.
type Transport struct{ Registry string }

// RoundTrip sends req.
func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" {
		if err := t.inTheClear(req); err != nil {
			if req.Body != nil {
				_ = req.Body.Close()
			}

			return nil, err
		}
	}

	return roots.Transport{}.RoundTrip(req)
}

// inTheClear refuses req, which goes by another scheme than https, when there is a login to
// t.Registry, or when that can't be told.
func (t Transport) inTheClear(req *http.Request) error {
	registry, err := name.NewRegistry(t.Registry)
	if err != nil {
		return fmt.Errorf("read the registry to ask: %w", err)
	}

	auth, err := keychain{}.ResolveContext(req.Context(), registry)
	if err != nil {
		return err
	}

	if auth != authn.Anonymous {
		return fmt.Errorf("%s is not asked by %s: there is a login to %s, which goes by "+
			"https alone", req.URL.Host, req.URL.Scheme, t.Registry)
	}

	return nil
}
