// Package main is a Dagger module that runs Dex, an OpenID Connect provider,
// as a Dagger service, with one client and nothing stored beyond the run.
//
// Omni signs its users in through an OpenID Connect provider, and starts only
// with one configured; Dex serves that role.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	_ "embed"
	"fmt"

	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/dex/internal/dagger"
)

// envFile pins Dex's image.
//
//go:embed env.yaml
var envFile []byte

const (
	// image is Dex's repository, and the setter that pins it.
	image = "ghcr.io/dexidp/dex"
	// port serves Dex's issuer over HTTP.
	port = 5556
	// bin is Dex's binary.
	bin = "dex"
	// configFile is where the module mounts Dex's configuration.
	configFile = "/etc/dex/config.yaml"
)

// Dex runs Dex, an OpenID Connect provider.
type Dex struct {
	// The name the service is bound under.
	Host string
	// The issuer URL clients reach Dex at, http://<host>:5556/dex.
	URL string
	// The client's ID.
	ClientID string
	// The client's secret.
	ClientSecret *dagger.Secret
	// Where the provider may send the client's users back to.
	RedirectURI string
}

// New returns a Dex bound under host, serving one client.
func New(
	// The client's ID.
	clientID string,
	// The client's secret.
	clientSecret *dagger.Secret,
	// Where the provider may send the client's users back to.
	redirectURI string,
	// The name the service is bound under.
	// +optional
	// +default="dex"
	host string,
) *Dex {
	return &Dex{
		Host:         host,
		URL:          fmt.Sprintf("http://%s:%d/dex", host, port),
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURI:  redirectURI,
	}
}

// Service returns Dex serving its issuer, URL, over HTTP to its one client.
// Bind it under Host.
func (m *Dex) Service() (*dagger.Service, error) {
	ref, err := workspace.Pinned(envFile, image)
	if err != nil {
		return nil, err
	}

	cfg, err := config(m.URL, m.ClientID, m.RedirectURI)
	if err != nil {
		return nil, err
	}

	return core.NewContainer().
		From(image+":"+ref).
		WithNewFile(configFile, cfg).
		WithSecretVariable(secretEnv, m.ClientSecret).
		WithExposedPort(port).
		AsService(dagger.ContainerAsServiceOpts{
			Args:          []string{bin, "serve", configFile},
			UseEntrypoint: true,
		}), nil
}

// secretEnv is the environment variable Dex reads the client's secret from,
// so the secret stays out of the configuration.
const secretEnv = "DEX_CLIENT_SECRET" //nolint:gosec // G101: a variable's name, not a credential

// config returns Dex's configuration: issuer, held in memory, with one
// client, whose secret Dex reads from secretEnv, and no approval screen. Dex
// starts only with a connector, so its password database is the one, and it
// holds no users.
func config(issuer, clientID, redirectURI string) (string, error) {
	b, err := yaml.Marshal(map[string]any{
		"issuer":           issuer,
		"storage":          map[string]any{"type": "memory"},
		"web":              map[string]any{"http": fmt.Sprintf("0.0.0.0:%d", port)},
		"oauth2":           map[string]any{"skipApprovalScreen": true},
		"enablePasswordDB": true,
		"staticClients": []map[string]any{{
			"id":           clientID,
			"name":         clientID,
			"secretEnv":    secretEnv,
			"redirectURIs": []string{redirectURI},
		}},
	})
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}

	return string(b), nil
}
