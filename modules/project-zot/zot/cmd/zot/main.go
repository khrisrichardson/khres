// Package main is a Dagger module that runs zot, an OCI registry built from
// source at the commit of the tag pinned in env.yaml, as a Dagger service, with
// nothing stored beyond the run.
//
// zot publishes no signed binary or image, so the module builds it with this
// workspace's Go, as a static binary that runs in a container of its own, with
// nothing else in it.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/zot/internal/dagger"
	gotool "dagger/zot/internal/dagger/clients/golang"
)

// envFile pins the tag zot is built from, and the commit it names.
//
//go:embed env.yaml
var envFile []byte

const (
	// repo is the git repository zot is built from.
	repo = "https://github.com/project-zot/zot"
	// setter is the setter of the tag of repo to build, and of the commit it
	// names, tag@sha1:<hex>, in env.yaml.
	setter = "https://github.com/project-zot/zot.git"
	// pkg is zot's main package.
	pkg = "./cmd/zot"
	// bin is where zot is installed.
	bin = "/usr/local/bin/zot"
	// port serves the registry, over TLS.
	port = 5000
	// configFile is where the module writes zot's configuration, and certFile
	// and keyFile where zot finds its certificate and key.
	configFile = "/etc/zot/config.json"
	certFile   = "/etc/zot/tls.crt"
	keyFile    = "/etc/zot/tls.key"
	// root is where zot stores what is pushed to it, inside the service's own
	// container, so each service starts empty.
	root = "/var/lib/zot"
	// lifetime is how long the registry's certificate lasts.
	lifetime = 24 * time.Hour
)

// Zot runs zot, an OCI registry.
type Zot struct {
	// The name the service is bound under, which its certificate names.
	Host string
	// The URL clients reach the registry at, https://<host>:5000.
	URL string
	// The registry's TLS certificate, PEM encoded, which a client trusts.
	Cert string
	// The certificate's private key.
	CertKey *dagger.Secret
}

// New returns a zot bound under host, with a certificate made for it.
func New(
	// The name the service is bound under.
	// +optional
	// +default="zot"
	host string,
) (*Zot, error) {
	cert, certKey, err := workspace.Certificate(host, lifetime, "zot-tls-key")
	if err != nil {
		return nil, err
	}

	return &Zot{
		Host:    host,
		URL:     fmt.Sprintf("https://%s:%d", host, port),
		Cert:    cert,
		CertKey: certKey,
	}, nil
}

// Service returns zot serving the OCI distribution API 1.1, referrers
// included, at URL, over TLS with Cert, without authentication. Bind it under
// Host.
func (m *Zot) Service(ctx context.Context) (*dagger.Service, error) {
	_, commit, err := pins.PinnedCommit(envFile, setter)
	if err != nil {
		return nil, err
	}

	cfg, err := config()
	if err != nil {
		return nil, err
	}
	// The commit, not the tag: a tag can be moved, and the git transformer
	// writes the commit a moved tag names, so the move shows in review.
	file := gotool.New(gotool.GolangOpts{Source: core.Git(repo).Commit(commit).Tree()}).
		Build().
		WithExec([]string{"-o", "/out/zot", pkg}).
		Container().
		File("/out/zot")
	// Build zot now, inside this call: built when the service starts, its
	// build would call the go module through this call's session, which has
	// closed by then.
	file, err = file.Sync(ctx)
	if err != nil {
		return nil, err
	}
	// zot is a static Go binary, so its container holds it alone, with its
	// configuration and a /tmp: no shell and no package manager.
	return core.NewContainer().
		WithFile(bin, file).
		WithDirectory("/tmp", core.NewDirectory()).
		WithNewFile(configFile, cfg).
		WithNewFile(certFile, m.Cert).
		WithMountedSecret(keyFile, m.CertKey).
		WithExposedPort(port).
		AsService(dagger.ContainerAsServiceOpts{
			Args: []string{bin, "serve", configFile},
		}), nil
}

// config returns zot's configuration: the OCI distribution API 1.1 on port,
// over TLS, storing in root, logging at info.
func config() (string, error) {
	b, err := json.MarshalIndent(map[string]any{
		"distSpecVersion": "1.1.1",
		"storage":         map[string]any{"rootDirectory": root},
		"http": map[string]any{
			"address": "0.0.0.0",
			"port":    strconv.Itoa(port),
			"tls":     map[string]any{"cert": certFile, "key": keyFile},
		},
		"log": map[string]any{"level": "info"},
	}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}

	return string(b), nil
}
