// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package integration asserts what a Talos cluster booted from this
// workspace's cluster template does beyond what talosctl health checks: the
// template's own patches, read back through the Talos and Kubernetes APIs.
//
// It runs against any cluster its client can reach, such as one talosctl
// cluster create starts on Docker, or the one talos-validate boot starts
// inside Dagger. TestCluster, in integration_test.go, runs it, and skips it
// unless given a cluster.
package integration

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	"github.com/siderolabs/talos/pkg/machinery/resources/kubespan"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	timeres "github.com/siderolabs/talos/pkg/machinery/resources/time"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	// poll is how often a condition that is not yet true is checked again.
	poll = 5 * time.Second
	// settle bounds how long a condition may take to become true once the
	// cluster is healthy: KubeSpan peers and system pods converge after it.
	settle = 5 * time.Minute
	// buildCache is the ID of the user volume the workers' build-cache patch
	// declares: Talos prefixes a user volume's name with u-.
	buildCache = "u-build-cache"
)

// Cluster says where the cluster is and what to do before the assertions.
type Cluster struct {
	// Endpoint is the Talos API endpoint the client connects through.
	Endpoint string
	// ControlPlanes and Workers are the nodes, by hostname or address.
	ControlPlanes, Workers []string
	// Bootstrap bootstraps etcd on the first control plane first.
	Bootstrap bool
	// Talosctl is the talosctl binary that checks the cluster's health.
	Talosctl string
	// Health bounds how long talosctl health waits for the cluster.
	Health time.Duration
}

// Suite asserts a cluster's configuration.
type Suite struct {
	suite.Suite

	// Cluster is the cluster under test.
	Cluster Cluster

	talos *client.Client
	kube  kubernetes.Interface
	// controlPlanes and workers are the nodes' addresses: Talos proxies a
	// request to a node by address, from the endpoint, which may not resolve
	// the names the test does.
	controlPlanes, workers []string
}

// SetupSuite connects to the cluster, bootstraps it if asked to, and waits
// until talosctl health passes, so each test starts from a healthy cluster.
func (s *Suite) SetupSuite() {
	if s.Cluster.Endpoint == "" {
		s.T().Skip("no cluster to test: set -talos.endpoint")
	}

	ctx := s.T().Context()

	var err error

	s.controlPlanes, err = addresses(ctx, s.Cluster.ControlPlanes)
	s.Require().NoError(err)
	s.Require().NotEmpty(s.controlPlanes, "no control plane")
	s.workers, err = addresses(ctx, s.Cluster.Workers)
	s.Require().NoError(err)

	s.talos, err = client.New(ctx, client.WithDefaultConfig(),
		client.WithEndpoints(s.Cluster.Endpoint))
	s.Require().NoError(err)
	first := client.WithNode(ctx, s.controlPlanes[0])
	s.Require().EventuallyWithT(func(c *assert.CollectT) {
		_, versionErr := s.talos.Version(first)
		assert.NoError(c, versionErr)
	}, settle, poll, "the Talos API never answered")

	if s.Cluster.Bootstrap {
		s.bootstrap(first)
	}
	// The kubeconfig exists once etcd is bootstrapped, before the cluster is
	// healthy, so a failing health check can say what Kubernetes sees.
	var kubeconfig []byte

	s.Require().EventuallyWithT(func(c *assert.CollectT) {
		var kubeconfigErr error

		kubeconfig, kubeconfigErr = s.talos.Kubeconfig(first)
		assert.NoError(c, kubeconfigErr)
	}, settle, poll, "no kubeconfig")

	rest, err := clientcmd.RESTConfigFromKubeConfig(kubeconfig)
	s.Require().NoError(err)
	s.kube, err = kubernetes.NewForConfig(rest)
	s.Require().NoError(err)
	s.health(ctx)
}

// TearDownSuite closes the Talos client.
func (s *Suite) TearDownSuite() {
	if s.talos != nil {
		s.NoError(s.talos.Close())
	}
}

// TestTimeSynced asserts every node's clock is in sync: the cluster's
// time-sync patch names an NTS server, and Talos reports the clock synced
// only once a server has answered.
func (s *Suite) TestTimeSynced() {
	for _, node := range s.nodes() {
		ctx := client.WithNode(s.T().Context(), node)
		s.EventuallyWithT(func(c *assert.CollectT) {
			st, err := safe.ReaderGetByID[*timeres.Status](ctx, s.talos.State(), timeres.StatusID)
			if assert.NoError(c, err) {
				assert.True(c, st.TypedSpec().Synced, "the clock is not synced")
			}
		}, settle, poll, "node %s", node)
	}
}

// TestVolumes asserts every node's system volumes are ready, and that each
// worker carries the build-cache volume the workers' patch declares. A node in
// a container has no disk to provision it on, so its phase is not asserted.
func (s *Suite) TestVolumes() {
	for _, node := range s.nodes() {
		ctx := client.WithNode(s.T().Context(), node)
		for _, id := range []string{"EPHEMERAL", "STATE"} {
			v, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, s.talos.State(), id)
			if s.NoError(err, "node %s: volume %s", node, id) {
				s.Equal(block.VolumePhaseReady, v.TypedSpec().Phase, "node %s: volume %s", node, id)
			}
		}
	}

	for _, node := range s.workers {
		ctx := client.WithNode(s.T().Context(), node)
		_, err := safe.ReaderGetByID[*block.VolumeStatus](ctx, s.talos.State(), buildCache)
		s.NoError(err, "worker %s has no %s volume", node, buildCache)
	}
}

// TestKubeSpanEnabled asserts the cluster's KubeSpan patch reached every node:
// each one's KubeSpan configuration is enabled.
func (s *Suite) TestKubeSpanEnabled() {
	for _, node := range s.nodes() {
		ctx := client.WithNode(s.T().Context(), node)

		cfg, err := safe.ReaderGetByID[*kubespan.Config](ctx, s.talos.State(), kubespan.ConfigID)
		if s.NoError(err, "node %s", node) {
			s.True(cfg.TypedSpec().Enabled, "node %s: KubeSpan is not enabled", node)
		}
	}
}

// TestKubeSpanPeersUp asserts KubeSpan runs: every node has a WireGuard peer
// for every other node, and each one is up.
//
// Talos derives a node's KubeSpan identity from the address of its first
// physical link, and starts KubeSpan only once it has one. A node in a
// container has only a veth link, which is not physical, so KubeSpan never
// starts there, under Dagger or Docker alike. The test is skipped on such a
// node, by Talos's own condition, so on a machine with a physical link a
// KubeSpan that fails to start still fails it.
func (s *Suite) TestKubeSpanPeersUp() {
	nodes := s.nodes()
	for _, node := range nodes {
		ctx := client.WithNode(s.T().Context(), node)

		_, err := safe.ReaderGetByID[*network.HardwareAddr](
			ctx, s.talos.State(), network.FirstHardwareAddr)
		if state.IsNotFoundError(err) {
			s.T().Skipf("node %s has no physical link, so Talos does not start KubeSpan on it", node)
		}

		s.Require().NoError(err, "node %s", node)

		ok := s.EventuallyWithT(func(c *assert.CollectT) {
			peers, err := safe.ReaderListAll[*kubespan.PeerStatus](ctx, s.talos.State())
			if !assert.NoError(c, err) {
				return
			}

			assert.Equal(c, len(nodes)-1, peers.Len(), "peers")

			for peer := range peers.All() {
				assert.Equal(c, kubespan.PeerStateUp, peer.TypedSpec().State,
					"peer %s", peer.TypedSpec().Label)
			}
		}, settle, poll, "node %s", node)
		if !ok {
			s.T().Log(s.kubespan(ctx))
		}
	}
}

// TestSystemPodsRunning asserts every kube-system pod is running. The
// cluster's image-verification patch admits only images their publishers
// signed, and every kube-system image comes from a registry it names, so a
// pod runs only if its image's signature verified.
func (s *Suite) TestSystemPodsRunning() {
	s.EventuallyWithT(func(c *assert.CollectT) {
		pods, err := s.kube.CoreV1().Pods(metav1.NamespaceSystem).
			List(s.T().Context(), metav1.ListOptions{})
		if !assert.NoError(c, err) {
			return
		}

		assert.NotEmpty(c, pods.Items)

		for i := range pods.Items {
			p := &pods.Items[i]
			assert.Equal(c, corev1.PodRunning, p.Status.Phase, "pod %s", p.Name)
		}
	}, settle, poll)
}

// TestNodesReady asserts Kubernetes has every node, and each is Ready.
func (s *Suite) TestNodesReady() {
	s.EventuallyWithT(func(c *assert.CollectT) {
		nodes, err := s.kube.CoreV1().Nodes().List(s.T().Context(), metav1.ListOptions{})
		if !assert.NoError(c, err) {
			return
		}

		assert.Len(c, nodes.Items, len(s.nodes()))

		for i := range nodes.Items {
			n := &nodes.Items[i]
			assert.True(c, ready(n), "node %s is not Ready", n.Name)
		}
	}, settle, poll)
}

// bootstrap bootstraps etcd, once the node accepts it: it refuses until its
// etcd is waiting to join, and again once etcd has been bootstrapped.
func (s *Suite) bootstrap(ctx context.Context) {
	s.Require().EventuallyWithT(func(c *assert.CollectT) {
		err := s.talos.Bootstrap(ctx, &machineapi.BootstrapRequest{})
		if status.Code(err) == codes.AlreadyExists {
			return
		}

		assert.NoError(c, err)
	}, settle, poll, "the control plane never accepted bootstrap")
}

// health waits until talosctl health passes: Sidero's own definition of a
// healthy cluster, from etcd to CoreDNS.
func (s *Suite) health(ctx context.Context) {
	args := []string{
		"health",
		"--endpoints", s.Cluster.Endpoint,
		"--nodes", s.controlPlanes[0],
		"--control-plane-nodes", strings.Join(s.controlPlanes, ","),
		"--wait-timeout", s.Cluster.Health.String(),
	}
	if len(s.workers) > 0 {
		args = append(args, "--worker-nodes", strings.Join(s.workers, ","))
	}
	//nolint:gosec // G204: the test's own talosctl, with the test's cluster addresses, no shell.
	out, err := exec.CommandContext(ctx, s.Cluster.Talosctl, args...).CombinedOutput()
	s.T().Logf("talosctl %s\n%s", strings.Join(args, " "), out)

	if err != nil {
		s.T().Log(s.diagnose(ctx))
	}

	s.Require().NoError(err, "talosctl health failed")
}

// diagnose describes what keeps kube-system from running: each pod's phase,
// any container that is waiting or has terminated, and why, and the namespace's
// warning events.
func (s *Suite) diagnose(ctx context.Context) string {
	var b strings.Builder

	pods, err := s.kube.CoreV1().Pods(metav1.NamespaceSystem).List(ctx, metav1.ListOptions{})
	if err != nil {
		return "list kube-system pods: " + err.Error()
	}

	b.WriteString("kube-system pods:\n")

	for i := range pods.Items {
		p := &pods.Items[i]
		fmt.Fprintf(&b, "  %s on %q: %s %s\n", p.Name, p.Spec.NodeName, p.Status.Phase, p.Status.Message)

		statuses := slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses)
		for j := range statuses {
			c := &statuses[j]
			switch st := c.State; {
			case st.Waiting != nil:
				fmt.Fprintf(&b, "    %s waiting: %s %s\n", c.Name, st.Waiting.Reason, st.Waiting.Message)
			case st.Terminated != nil:
				fmt.Fprintf(&b, "    %s terminated: %s %s\n",
					c.Name, st.Terminated.Reason, st.Terminated.Message)
			}
		}
	}

	events, err := s.kube.CoreV1().Events(metav1.NamespaceSystem).List(ctx, metav1.ListOptions{
		FieldSelector: "type=" + corev1.EventTypeWarning,
	})
	if err != nil {
		return b.String() + "list kube-system events: " + err.Error()
	}

	b.WriteString("kube-system warnings:\n")

	for i := range events.Items {
		e := &events.Items[i]
		fmt.Fprintf(&b, "  %s/%s %s (x%d): %s\n",
			e.InvolvedObject.Kind, e.InvolvedObject.Name, e.Reason, e.Count, e.Message)
	}

	return b.String()
}

// nodes returns every node's address.
func (s *Suite) nodes() []string {
	return append(append([]string{}, s.controlPlanes...), s.workers...)
}

// kubespan describes what a node knows that KubeSpan builds its peers from:
// its own identity, its kubespan link, and each affiliate, merged and as each
// registry reported it, with the KubeSpan details it carries.
func (s *Suite) kubespan(ctx context.Context) string {
	var b strings.Builder

	id, idErr := safe.ReaderGetByID[*kubespan.Identity](ctx, s.talos.State(), kubespan.LocalIdentity)
	if idErr != nil {
		fmt.Fprintf(&b, "identity: %v\n", idErr)
	} else {
		fmt.Fprintf(&b, "identity: %s, key %s\n", id.TypedSpec().Address, id.TypedSpec().PublicKey)
	}

	link, linkErr := safe.ReaderGetByID[*network.LinkStatus](ctx, s.talos.State(), "kubespan")
	if linkErr != nil {
		fmt.Fprintf(&b, "kubespan link: %v\n", linkErr)
	} else {
		fmt.Fprintf(&b, "kubespan link: %s\n", link.TypedSpec().OperationalState)
	}

	for _, ns := range []resource.Namespace{cluster.NamespaceName, cluster.RawNamespaceName} {
		affiliates, err := safe.ReaderList[*cluster.Affiliate](ctx, s.talos.State(),
			resource.NewMetadata(ns, cluster.AffiliateType, "", resource.VersionUndefined))
		if err != nil {
			fmt.Fprintf(&b, "%s affiliates: %v\n", ns, err)

			continue
		}

		fmt.Fprintf(&b, "%s affiliates:\n", ns)

		for a := range affiliates.All() {
			spec := a.TypedSpec()
			fmt.Fprintf(&b, "  %s %s %v: kubespan address %v, key %q, endpoints %v\n",
				a.Metadata().ID(), spec.Hostname, spec.Addresses,
				spec.KubeSpan.Address, spec.KubeSpan.PublicKey, spec.KubeSpan.Endpoints)
		}
	}

	return b.String()
}

// ready reports whether a node's Ready condition is true.
func ready(n *corev1.Node) bool {
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.Status == corev1.ConditionTrue
		}
	}

	return false
}

// addresses resolves each host to its first IPv4 address, or keeps it if it is
// already an address.
func addresses(ctx context.Context, hosts []string) ([]string, error) {
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if net.ParseIP(h) != nil {
			out = append(out, h)

			continue
		}

		ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", h)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", h, err)
		}

		if len(ips) == 0 {
			return nil, errors.New("resolve " + h + ": no IPv4 address")
		}

		out = append(out, ips[0].String())
	}

	return out, nil
}
