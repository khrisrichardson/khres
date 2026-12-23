// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/certificate"

	"dagger/image-factory/internal/dagger"
	"dagger/image-factory/internal/dagger/clients/zot"
)

const (
	// registry is the name the factory's zot registry is bound under, which its
	// certificate names.
	registry = "registry"
	// registryPort serves the registry, over TLS.
	registryPort = 5000
	// registryBin is where zot is installed.
	registryBin = "/usr/local/bin/zot"
	// registryConfigFile is where the module writes zot's configuration, and
	// registryCertFile and registryKeyFile where zot finds its certificate and
	// key.
	registryConfigFile = "/etc/zot/config.json"
	registryCertFile   = "/etc/zot/tls.crt"
	registryKeyFile    = "/etc/zot/tls.key"
	// registryRoot is where zot stores what is pushed to it, inside the
	// service's own container, so each service starts empty.
	registryRoot = "/var/lib/zot"
	// registryLifetime is how long the registry's certificate lasts.
	registryLifetime = 24 * time.Hour
)

// newRegistry returns zot serving the OCI distribution API 1.1, referrers
// included, on registryPort, over TLS and without authentication, to bind
// under registry; and the certificate made for it, PEM encoded, for the
// factory to trust.
func newRegistry(ctx context.Context) (service *dagger.Service, cert string, err error) {
	cert, certKey, err := certificate.SelfSigned(registry, registryLifetime, "zot-tls-key")
	if err != nil {
		return nil, "", err
	}

	cfg, err := registryConfig()
	if err != nil {
		return nil, "", err
	}
	// Build zot now, while this call's session is open: built when the service
	// starts, its build would call the zot module through this call's session,
	// which has closed by then.
	bin, err := zot.New().Binary().Sync(ctx)
	if err != nil {
		return nil, "", err
	}
	// zot is a static Go binary, so its container holds it alone, with its
	// configuration and a /tmp: no shell and no package manager.
	return core.NewContainer().
		WithFile(registryBin, bin).
		WithDirectory("/tmp", core.NewDirectory()).
		WithNewFile(registryConfigFile, cfg).
		WithNewFile(registryCertFile, cert).
		WithMountedSecret(registryKeyFile, certKey).
		WithExposedPort(registryPort).
		AsService(dagger.ContainerAsServiceOpts{
			Args: []string{registryBin, "serve", registryConfigFile},
		}), cert, nil
}

// registryConfig returns zot's configuration: the OCI distribution API 1.1 on
// registryPort, over TLS, storing in registryRoot, logging at info.
func registryConfig() (string, error) {
	b, err := json.MarshalIndent(map[string]any{
		"distSpecVersion": "1.1.1",
		"storage":         map[string]any{"rootDirectory": registryRoot},
		"http": map[string]any{
			"address": "0.0.0.0",
			"port":    strconv.Itoa(registryPort),
			"tls":     map[string]any{"cert": registryCertFile, "key": registryKeyFile},
		},
		"log": map[string]any{"level": "info"},
	}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal zot's config: %w", err)
	}

	return string(b), nil
}
