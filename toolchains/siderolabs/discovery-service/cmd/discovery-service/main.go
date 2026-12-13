// Package main is a Dagger module that runs Sidero Labs' discovery service, the
// cluster membership and KubeSpan peer registry Talos nodes share, as a Dagger
// service.
//
// Talos uses the public instance at discovery.talos.dev unless its machine
// config names another. A test cluster that names this one instead registers
// nowhere outside the run, and starts from an empty registry every time.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	_ "embed"
	"fmt"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"

	"dagger/discovery-service/internal/dagger"
)

// envFile pins the discovery service's image.
//
//go:embed env.yaml
var envFile []byte

const (
	// image is the discovery service's repository, and the setter that pins it.
	image = "ghcr.io/siderolabs/discovery-service"
	// port serves the discovery API, gRPC without TLS.
	port = 3000
)

// DiscoveryService runs Sidero Labs' discovery service.
type DiscoveryService struct {
	// The name the service is bound under.
	Host string
	// The URL clients reach it at, http://<host>:3000, which a Talos node's
	// DiscoveryServiceConfig names as its endpoint: Talos connects without TLS
	// to an http endpoint.
	URL string
}

// New returns a discovery service to bind under host.
func New(
	// The name the service is bound under.
	// +optional
	// +default="discovery-service"
	host string,
) *DiscoveryService {
	return &DiscoveryService{Host: host, URL: fmt.Sprintf("http://%s:%d", host, port)}
}

// Service returns the discovery service, serving gRPC without TLS at
// URL. It keeps its registry in memory only, with no snapshots, so each
// run starts empty.
func (*DiscoveryService) Service() (*dagger.Service, error) {
	ref, err := workspace.Pinned(envFile, image)
	if err != nil {
		return nil, err
	}

	return core.NewContainer().
		From(image + ":" + ref).
		WithExposedPort(port).
		AsService(dagger.ContainerAsServiceOpts{
			Args:          []string{"--snapshots-enabled=false"},
			UseEntrypoint: true,
		}), nil
}
