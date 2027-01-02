// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pins registers how the version a Helm chart is pinned at is looked up, so a program
// that moves pins asks the chart's server when it imports this package.
package pins

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/helm/helm/pkg/pins/internal/charts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// purls starts the purl of a Helm chart.
const purls = "pkg:helm/"

// errNoServer is why a chart whose purl names no server can't be looked up.
var errNoServer = errors.New("charts have no public registry, and its purl names no server of " +
	"its own, by repository_url")

//nolint:gochecknoinits // a reader registers itself in init, as a database/sql driver does
func init() { apply.RegisterVersions(purls, standing(nil)) }

// standing returns what asks with client how a version of a chart stands at the server that its
// purl names. One is in good standing when its archive is what the server's index lists, and
// withdrawn when the chart is deprecated at it.
func standing(client *http.Client) apply.ReadVersion {
	return func(ctx context.Context, name, version string) (apply.Standing, error) {
		address, ok := marker.OtherRegistry(purls + name)
		if !ok {
			return apply.Standing{}, errNoServer
		}

		chart, _, _ := strings.Cut(name, "?")
		server := &charts.Server{URL: address, Client: client}

		listed, ok, err := server.Version(ctx, chart, version)

		switch {
		case errors.Is(err, fetch.ErrNotFound):
			return apply.Standing{Missing: address + " has no such chart"}, nil
		case err != nil:
			return apply.Standing{}, err
		case !ok:
			return apply.Standing{Missing: "the index of " + address + " does not list it"}, nil
		case listed.Deprecated:
			return apply.Standing{Withdrawn: "the chart is deprecated there, as its index says"}, nil
		}

		altered, err := server.Altered(ctx, &listed)

		return apply.Standing{Altered: altered}, err
	}
}
