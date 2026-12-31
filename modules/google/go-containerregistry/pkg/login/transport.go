// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package login

import (
	"fmt"
	"net/http"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
)

// Transport sends what is asked about Registry, a host such as ghcr.io, as roots.Transport
// does. When the logins that With gave the request's context have one to Registry, it sends
// nothing in the clear, neither there nor to the server that Registry takes tokens from.
//
// go-containerregistry asks a registry on this host or at a private address by http too, when
// https fails or is slow, and logs in to whichever answers first.
type Transport struct{ Registry string }

// RoundTrip sends req.
func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	logins, _ := req.Context().Value(key{}).(*Logins)

	if req.URL.Scheme != "https" && logins.has(t.Registry) {
		if req.Body != nil {
			_ = req.Body.Close()
		}

		return nil, fmt.Errorf("%s is not asked by %s: there is a login to %s, which goes by "+
			"https alone", req.URL.Host, req.URL.Scheme, t.Registry)
	}

	return roots.Transport{}.RoundTrip(req)
}

// has reports whether l has a login to registry, of any kind.
func (l *Logins) has(registry string) bool {
	if l == nil {
		return false
	}

	_, ok := l.byHost[hostOf(registry)]

	return ok
}
