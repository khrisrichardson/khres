// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package integration_test

import (
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/khrisrichardson/khres/toolchains/siderolabs/talos/internal/integration"
)

var (
	endpoint = flag.String("talos.endpoint", "",
		"the Talos API endpoint; the suite skips without one")
	controlPlanes = flag.String("talos.controlplanes", "",
		"the control plane nodes, comma-separated, by hostname or address")
	workers = flag.String("talos.workers", "",
		"the worker nodes, comma-separated, by hostname or address")
	bootstrap = flag.Bool("talos.bootstrap", false,
		"bootstrap etcd on the first control plane before the tests")
	talosctl = flag.String("talos.talosctl", "talosctl",
		"the talosctl binary that checks the cluster's health")
	health = flag.Duration("talos.health", 15*time.Minute,
		"how long talosctl health waits for the cluster")
)

// TestCluster asserts the cluster the flags name, with the client config
// TALOSCONFIG or ~/.talos/config holds.
func TestCluster(t *testing.T) {
	suite.Run(t, &integration.Suite{Cluster: integration.Cluster{
		Endpoint:      *endpoint,
		ControlPlanes: split(*controlPlanes),
		Workers:       split(*workers),
		Bootstrap:     *bootstrap,
		Talosctl:      *talosctl,
		Health:        *health,
	}})
}

// split splits a comma-separated list, dropping empty entries.
func split(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
}
