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
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	clustercfg "github.com/siderolabs/talos/pkg/machinery/config/types/cluster"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg/cluster/template"

	"dagger/talos-validate/internal/dagger"
	discoveryservice "dagger/talos-validate/internal/dagger/clients/discovery-service"
	gotool "dagger/talos-validate/internal/dagger/clients/golang"
	"dagger/talos-validate/internal/dagger/clients/talos"
	"dagger/talos-validate/internal/dagger/clients/talosctl"
)

const (
	// suite is the Go module of the integration suite Boot runs.
	suite = "modules/siderolabs/talos/internal/integration"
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
var bootFiles = declaration.Files{
	Inputs: []string{template.Files, declaration.Attributes, suite + "/**"},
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
//
// Its receipt examines each template it boots, and finds at each one whose
// cluster does not pass the suite, with the tests that failed. A template that
// pins a Talos the talos module does not boot could not run, and is no
// finding, since the template is not wrong: only the module cannot boot it. A
// cluster that cannot be started could not run, and neither could a workspace
// with no template.
// +check
func (*TalosValidate) Boot(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "talos-validate boot", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, bootFiles)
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

		var (
			examined []string
			found    []finding
			errs     []error
		)

		for path, t := range templates {
			if t.Talos != booted {
				errs = append(errs, fmt.Errorf("%s: pins Talos %s, but the talos module boots %s",
					path, t.Talos, booted))

				continue
			}

			failed, err := boot(ctx, src, path, t)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", path, err))

				continue
			}

			examined = append(examined, path)

			if failed != "" {
				found = append(found, finding{path, ruleSuiteFails, failed})
			}
		}

		if err := errors.Join(errs...); err != nil {
			return err
		}

		// The suite says nothing of the template its cluster was made from.
		outcome.Given(run, outcome.KindFile, examined...)
		judge(run, found)

		return nil
	})
}

// ruleSuiteFails is the rule of a template whose cluster boots but does not
// pass the integration suite.
const ruleSuiteFails = "suite-fails"

// suiteFailed returns what the suite's run said when err is its exec failing,
// the tests that failed, as a failing suite fails it. Any other error, such as
// a node that cannot be started, is not one and tells nothing of the
// template.
func suiteFailed(err error) (said string, ok bool) {
	exec, ok := errors.AsType[*core.ExecError](err)
	if !ok || len(exec.Cmd) < 2 || exec.Cmd[0] != "go" || exec.Cmd[1] != "test" {
		return "", false
	}

	var failed []string

	for line := range strings.Lines(exec.Stdout) {
		if test, ok := strings.CutPrefix(strings.TrimSpace(line), "--- FAIL: "); ok {
			failed = append(failed, test)
		}
	}

	if len(failed) == 0 {
		return fmt.Sprintf("the integration suite fails, exiting %d", exec.ExitCode), true
	}

	return "the integration suite fails: " + strings.Join(failed, "; "), true
}

// boot boots one template's cluster and runs the suite against it, and
// returns what the suite said when it fails, and why it could not run.
func boot(
	ctx context.Context, src *dagger.Directory, path string, t *template.Template,
) (failed string, err error) {
	// Every run renders fresh secrets, so no two runs share a cluster's identity.
	run := rand.Text()
	registry := discoveryservice.New()

	discovery, err := registry.Host(ctx)
	if err != nil {
		return "", err
	}

	discoveryURL, err := registry.URL(ctx)
	if err != nil {
		return "", err
	}

	patch, err := discoveryPatch(discoveryURL)
	if err != nil {
		return "", err
	}

	ctl := stable(src).
		WithEnvVariable("KHRES_RUN", run).
		WithNewFile(patchFile, patch)

	endpoint, err := clusterEndpoint(ctx, controlPlane)
	if err != nil {
		return "", err
	}

	rendered, err := render(ctl, path, t, endpoint, "", patchFile)
	if err != nil {
		return "", err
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
		return "", err
	}

	workerConfig, err := secret("worker.yaml")
	if err != nil {
		return "", err
	}

	clientConfig, err := secret("talosconfig")
	if err != nil {
		return "", err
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
	if said, ok := suiteFailed(err); ok {
		return said, nil
	}

	return "", err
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
