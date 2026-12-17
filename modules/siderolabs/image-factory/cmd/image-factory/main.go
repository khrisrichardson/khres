// Package main is a Dagger module that runs Sidero Labs' Image Factory, which
// builds Talos boot media and installer images from a schematic, as a Dagger
// service.
//
// The factory pulls Talos's own images from ghcr.io and verifies Sidero's
// signatures on them, as it does by default. What it writes, schematics,
// installer images and cached assets, goes to a zot registry bound beside it,
// over TLS, so a run publishes nothing and starts empty.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"fmt"
	"net/url"

	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/image-factory/internal/dagger"
	"dagger/image-factory/internal/dagger/clients/zot"
)

// envFile pins the Image Factory's image.
//
//go:embed env.yaml
var envFile []byte

const (
	// image is the Image Factory's repository, and the setter that pins it.
	image = "ghcr.io/siderolabs/image-factory"
	// port serves the factory's API, UI, boot assets and installer images,
	// over HTTP without TLS.
	port = 8080
	// configFile is where the module writes the factory's configuration.
	configFile = "/etc/image-factory/config.yaml"
	// keyFile is where the cache signing key is mounted.
	keyFile = "/etc/image-factory/cache-signing-key.key"
	// registry is the name the factory's zot registry is bound under.
	registry = "registry"
	// registryTrust is where the factory finds the registry's certificate:
	// the image keeps its CA bundle as a file in /etc/ssl/certs, and Go trusts
	// every file there, so the factory trusts the registry and still trusts
	// ghcr.io.
	registryTrust = "/etc/ssl/certs/registry.crt"
)

// ImageFactory runs Sidero Labs' Image Factory.
type ImageFactory struct {
	// The name the service is bound under.
	Host string
	// The URL clients reach the factory at, http://<host>:8080, which it puts
	// in the links and redirects it returns.
	URL string
	// The ECDSA P-256 private key, PEM encoded, the factory signs its cached
	// assets with.
	SigningKey *dagger.Secret
}

// New returns an Image Factory bound under host, signing with signingKey, or
// with a key made for it when none is given.
func New(
	// The name the service is bound under.
	// +optional
	// +default="image-factory"
	host string,
	// The ECDSA P-256 private key, PEM encoded, the factory signs its cached
	// assets with. A new key when not given.
	// +optional
	signingKey *dagger.Secret,
) (*ImageFactory, error) {
	if signingKey == nil {
		var err error
		if signingKey, err = newSigningKey(); err != nil {
			return nil, err
		}
	}

	return &ImageFactory{
		Host:       host,
		URL:        fmt.Sprintf("http://%s:%d", host, port),
		SigningKey: signingKey,
	}, nil
}

// Service returns the Image Factory serving at URL, over HTTP without TLS and
// without authentication, with its own zot registry for what it writes. Bind
// it under Host.
//
// Each call returns a factory with its own registry, so call it once and bind
// the result wherever it is needed.
func (m *ImageFactory) Service(ctx context.Context) (*dagger.Service, error) {
	ref, err := pins.Pinned(envFile, image)
	if err != nil {
		return nil, err
	}

	reg := zot.New(zot.ZotOpts{Host: registry})

	regURL, err := reg.URL(ctx)
	if err != nil {
		return nil, err
	}

	cert, err := reg.Cert(ctx)
	if err != nil {
		return nil, err
	}

	regAddr, err := url.Parse(regURL)
	if err != nil {
		return nil, fmt.Errorf("parse zot's URL: %w", err)
	}

	cfg, err := config(m.URL, regAddr.Host)
	if err != nil {
		return nil, err
	}
	// Resolve the call to zot now, while this call's session is open; zot
	// builds itself inside that call.
	zotService, err := reg.Service().Sync(ctx)
	if err != nil {
		return nil, err
	}

	return core.NewContainer().
		From(image+":"+ref).
		WithNewFile(configFile, cfg).
		WithNewFile(registryTrust, cert).
		WithMountedSecret(keyFile, m.SigningKey).
		WithServiceBinding(registry, zotService).
		WithExposedPort(port).
		AsService(dagger.ContainerAsServiceOpts{
			Args:          []string{"--config=" + configFile},
			UseEntrypoint: true,
		}), nil
}

// config returns the factory's configuration, at externalURL: its defaults, but with
// every repository it writes in the registry at registryAddr, host:port.
func config(externalURL, registryAddr string) (string, error) {
	repo := func(namespace, repository string) map[string]any {
		r := map[string]any{
			"registry":  registryAddr,
			"namespace": namespace,
		}
		if repository != "" {
			r["repository"] = repository
		}

		return r
	}

	b, err := yaml.Marshal(map[string]any{
		"http": map[string]any{"externalURL": externalURL},
		"artifacts": map[string]any{
			"schematic": repo("image-factory", "schematic"),
			"installer": map[string]any{"internal": repo("siderolabs", "")},
		},
		"cache": map[string]any{
			"oci":            repo("image-factory", "cache"),
			"signingKeyPath": keyFile,
		},
	})
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}

	return string(b), nil
}

// newSigningKey returns a new ECDSA P-256 private key, PEM encoded as
// openssl ecparam writes it, as a secret named after its public key.
func newSigningKey() (*dagger.Secret, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate signing key: %w", err)
	}

	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("marshal signing key: %w", err)
	}

	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("marshal public key: %w", err)
	}

	return workspace.Secret("image-factory-signing-key", pub,
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))), nil
}
