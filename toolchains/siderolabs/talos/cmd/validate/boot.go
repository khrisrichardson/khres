// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"dagger.io/dagger/core"

	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	clustercfg "github.com/siderolabs/talos/pkg/machinery/config/types/cluster"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/discover"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/siderolabs/omni/pkg/clustertemplate"

	"dagger/talos-validate/internal/dagger"
	discoveryservice "dagger/talos-validate/internal/dagger/clients/discovery-service"
	gotool "dagger/talos-validate/internal/dagger/clients/golang"
	"dagger/talos-validate/internal/dagger/clients/talos"
	"dagger/talos-validate/internal/dagger/clients/talosctl"
)

const (
	// suite is the Go module of the integration suite Boot runs.
	suite = "toolchains/siderolabs/talos/internal/integration"
	// Hostnames the nodes are bound under, which the rendered configs name.
	controlPlane = "controlplane"
	worker       = "worker"
	// discoveryName is the name talosctl gen config gives the discovery
	// service document it writes, which discoveryPatch replaces.
	discoveryName = "default"
	// patchFile is where discoveryPatch's patch is written for talosctl gen
	// config.
	patchFile = "/patches/discovery.yaml"
	// talosctlBin is where the suite finds talosctl.
	talosctlBin = "/usr/local/bin/talosctl"
	// talosconfig is where the suite finds its client config.
	talosconfig = "/talosconfig"
)

// bootFiles is what Boot reads: the cluster templates and their patches,
// .gitattributes, which says which is generated, and the integration suite's
// module.
var bootFiles = workspace.Files{
	Reads: []string{workspace.ClusterTemplates, workspace.Attributes, suite + "/**"},
}

// Boot fails when an Omni cluster template's cluster does not boot and pass the integration suite.
//
// Each template gets a control plane and a worker inside Dagger, rendered with
// its patches as the clusters check renders them, from fresh secrets, and run
// as Talos nodes by the talos module, with a discovery service of their own in
// place of the public one. The suite bootstraps etcd, waits until talosctl
// health passes, then asserts what the template's patches configure: synced
// clocks, ready system volumes, the workers' build-cache volume declared,
// KubeSpan enabled, and every kube-system pod running past image verification.
// It skips the KubeSpan peer test where Talos cannot start KubeSpan, as in a
// container, which has no physical link. It takes minutes, and its nodes run
// privileged.
// +check
func (*TalosValidate) Boot(ctx context.Context, ws *dagger.Workspace) error {
	src, err := discover.Resolved(ctx, ws, bootFiles)
	if err != nil {
		return err
	}

	templates, err := clusterTemplates(ctx, src)
	if err != nil {
		return err
	}

	booted, err := talos.New().Pinned(ctx)
	if err != nil {
		return err
	}

	var errs []error

	for path, t := range templates {
		if t.Talos != booted {
			errs = append(errs, fmt.Errorf("%s: pins Talos %s, but the talos module boots %s",
				path, t.Talos, booted))

			continue
		}

		if err := boot(ctx, src, path, t); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, workspace.Explain(err)))
		}
	}

	return errors.Join(errs...)
}

// boot boots one template's cluster and runs the suite against it.
func boot(
	ctx context.Context, src *dagger.Directory, path string, t *clustertemplate.Template,
) error {
	// Every run renders fresh secrets, so no two runs share a cluster's identity.
	run := rand.Text()
	registry := discoveryservice.New()

	discovery, err := registry.Host(ctx)
	if err != nil {
		return err
	}

	discoveryURL, err := registry.URL(ctx)
	if err != nil {
		return err
	}

	patch, err := discoveryPatch(discoveryURL)
	if err != nil {
		return err
	}

	ctl := stable(src).
		WithEnvVariable("KHRES_RUN", run).
		WithNewFile(patchFile, patch)

	endpoint, err := clusterEndpoint(ctx, controlPlane)
	if err != nil {
		return err
	}

	rendered, err := render(ctl, path, t, endpoint, patchFile)
	if err != nil {
		return err
	}
	// The machine configs and talosconfig hold a PKI talosctl makes for this
	// run, named by run, so a run's credentials open nothing beyond its own
	// cluster. They are passed on as secrets, so no log or trace shows them.
	configs := rendered.Directory(out)
	secret := func(file string) (*dagger.Secret, error) {
		contents, readErr := configs.File(file).Contents(ctx)
		if readErr != nil {
			return nil, fmt.Errorf("read %s: %w", file, readErr)
		}

		return core.SetSecret("talos-"+strings.TrimSuffix(file, ".yaml")+"-"+run, contents), nil
	}

	cpConfig, err := secret("controlplane.yaml")
	if err != nil {
		return err
	}

	workerConfig, err := secret("worker.yaml")
	if err != nil {
		return err
	}

	clientConfig, err := secret("talosconfig")
	if err != nil {
		return err
	}

	discoveryService := registry.Service()
	cp := talos.New().Node(cpConfig, controlPlane).
		WithServiceBinding(discovery, discoveryService).
		Service()
	wk := talos.New().Node(workerConfig, worker).
		WithServiceBinding(discovery, discoveryService).
		WithServiceBinding(controlPlane, cp).
		Service()

	_, err = gotool.New(gotool.GolangOpts{Source: src.Directory(suite)}).Ctr().
		WithFile(talosctlBin, talosctl.New().Binary()).
		WithMountedSecret(talosconfig, clientConfig).
		WithEnvVariable("TALOSCONFIG", talosconfig).
		WithEnvVariable("KHRES_RUN", run).
		WithServiceBinding(controlPlane, cp).
		WithServiceBinding(worker, wk).
		WithExec([]string{
			"go", "test", "-count=1", "-v", "-timeout=40m", "./...",
			"-args",
			"-talos.endpoint=" + controlPlane,
			"-talos.controlplanes=" + controlPlane,
			"-talos.workers=" + worker,
			"-talos.bootstrap",
			"-talos.talosctl=" + talosctlBin,
		}).
		Sync(ctx)

	return err
}

// discoveryPatch returns the patch that points every node at the run's own
// discovery service, at endpoint, in place of the public one talosctl gen
// config names: a patch replaces the document of its kind and name.
func discoveryPatch(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("parse the discovery service URL: %w", err)
	}

	doc := clustercfg.NewDiscoveryServiceConfigV1Alpha1(discoveryName, u)

	patch, err := encoder.NewEncoder(doc, encoder.WithComments(encoder.CommentsDisabled)).Encode()
	if err != nil {
		return "", fmt.Errorf("encode the discovery patch: %w", err)
	}

	return string(patch), nil
}

// clusterEndpoint returns the URL of the Kubernetes API a control plane bound
// under host serves, as the talos module gives it.
func clusterEndpoint(ctx context.Context, host string) (string, error) {
	return talos.New().ClusterEndpoint(ctx, host)
}
