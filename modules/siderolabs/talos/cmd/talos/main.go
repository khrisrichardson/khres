// Package main is a Dagger module that boots Talos Linux nodes as Dagger
// services, with nothing but Dagger on the host.
//
// A node is the Talos image env.yaml pins, run the way talosctl cluster create
// runs one on Docker, in pkg/provision/providers/docker/node.go of
// siderolabs/talos: on the container platform, with its machine config in
// USERDATA, with root capabilities, tmpfs at /run, /system and /tmp, and fresh
// EPHEMERAL and STATE directories. Docker writes /etc/hostname and Dagger
// does not, so the node is given one: machined seeds its hostname from it.
//
// Dagger binds services through /etc/hosts, which Talos replaces with its own,
// so a node runs the userdata program first: it adds those names, and the
// node's own, to the machine config, then starts Talos's init.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/talos/internal/dagger"
	gotool "dagger/talos/internal/dagger/clients/golang"
)

// envFile pins the Talos image.
//
//go:embed env.yaml
var envFile []byte

const (
	// image is the Talos image's repository, and the setter that pins it.
	image = "ghcr.io/siderolabs/talos"
	// apidPort serves the Talos API; a node is up once it answers there.
	apidPort = 50000
	// userdataBin is where the userdata program, which runs before Talos's
	// init, is installed: see userdata/main.go.
	userdataBin = "/usr/local/bin/userdata"
	// kubernetesPort serves a control plane's Kubernetes API.
	kubernetesPort = 6443
)

// Ports Talos listens on besides apid, none of which is open when the node
// starts: trustd and the Kubernetes API serve only on a control plane, the API
// only once etcd is bootstrapped, and KubeSpan only once it has peers.
var later = []struct {
	port     int
	protocol dagger.NetworkProtocol
}{
	{50001, dagger.NetworkProtocolTcp},          // trustd
	{kubernetesPort, dagger.NetworkProtocolTcp}, // the Kubernetes API
	{51820, dagger.NetworkProtocolUdp},          // KubeSpan's WireGuard
}

var (
	// tmpfs are the directories Talos expects on tmpfs.
	tmpfs = []string{"/run", "/system", "/tmp"}
	// kept are EPHEMERAL and STATE, which Docker gives volumes of their own.
	// Each node gets fresh ones, on tmpfs, since containerd keeps its images
	// under /var and cannot stack its overlays on the container's own. Docker
	// also gives volumes to the overlays of constants.Overlays, such as /opt,
	// only because its root filesystem is read-only; Docker fills a new volume
	// with the image's files, while a Dagger mount starts empty and would hide
	// them, the CNI plugins in /opt/cni/bin among them. Dagger's root filesystem
	// is writable, so those stay as the image has them.
	kept = []string{"/var", "/system/state"}
)

// Talos boots Talos Linux nodes.
type Talos struct{}

// Pinned returns the Talos version of the pinned image, such as v1.14.7.
func (*Talos) Pinned() (string, error) {
	version, _, err := pins.PinnedDigest(envFile, image)
	if err != nil {
		return "", err
	}

	return version, nil
}

// ClusterEndpoint returns the URL of the Kubernetes API that a control plane
// bound under host serves, as talosctl gen config takes it.
func (*Talos) ClusterEndpoint(host string) string {
	return fmt.Sprintf("https://%s:%d", host, kubernetesPort)
}

// Node is a Talos node, not yet started.
type Node struct {
	// The node's container, with its machine config and the mounts Talos needs.
	Ctr *dagger.Container
}

// Node returns a Talos node that boots config, under hostname.
//
// Bind it to the services it needs, such as a discovery service or, for a
// worker, its control plane, then start it with Service. Bind it to other
// nodes and clients under hostname, the name the machine config's endpoints
// use.
func (*Talos) Node(
	ctx context.Context,
	// The node's machine config, as talosctl gen config writes it.
	config *dagger.Secret,
	// The node's hostname.
	hostname string,
) (*Node, error) {
	ref, err := pins.Pinned(envFile, image)
	if err != nil {
		return nil, err
	}

	plain, err := config.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the machine config: %w", err)
	}
	// Named for its contents, so two nodes' configs never share a secret.
	encoded := workspace.Secret("talos-userdata", []byte(plain),
		base64.StdEncoding.EncodeToString([]byte(plain)))

	ctr := core.NewContainer().From(image + ":" + ref)

	init, err := ctr.Entrypoint(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the image's entrypoint: %w", err)
	}

	ctr = ctr.
		WithFile(userdataBin, userdata()).
		WithEntrypoint(append([]string{userdataBin}, init...)).
		WithNewFile("/etc/hostname", hostname+"\n").
		WithEnvVariable("PLATFORM", "container").
		WithSecretVariable("USERDATA", encoded)
	for _, dir := range tmpfs {
		ctr = ctr.WithMountedTemp(dir)
	}

	for _, dir := range kept {
		ctr = ctr.WithMountedTemp(dir)
	}

	ctr = ctr.WithExposedPort(apidPort)
	for _, p := range later {
		ctr = ctr.WithExposedPort(p.port, dagger.ContainerWithExposedPortOpts{
			Protocol:                    p.protocol,
			ExperimentalSkipHealthcheck: true,
		})
	}

	return &Node{Ctr: ctr}, nil
}

// WithServiceBinding binds service to the node under alias.
func (n *Node) WithServiceBinding(alias string, service *dagger.Service) *Node {
	return &Node{Ctr: n.Ctr.WithServiceBinding(alias, service)}
}

// Service starts the node. It is up once the Talos API answers, before etcd is
// bootstrapped, so a client can bootstrap it: every port Talos serves is
// exposed, but only the API is waited for.
func (n *Node) Service() *dagger.Service {
	return n.Ctr.AsService(dagger.ContainerAsServiceOpts{
		UseEntrypoint: true,
		// Talos's init mounts filesystems, configures the network and runs
		// containerd, which need the engine's root capabilities.
		InsecureRootCapabilities: true,
		// Talos's own init, machined, is PID 1.
		NoInit: true,
	})
}

// userdata builds the userdata program from this module's source, as a static
// binary, since the Talos image has no C library.
func userdata() *dagger.File {
	const out = "/out/userdata"

	return gotool.New(gotool.GolangOpts{Source: core.NewCurrentModule().Source()}).Ctr().
		WithExec([]string{"go", "build", "-o", out, "./userdata"}).
		File(out)
}
