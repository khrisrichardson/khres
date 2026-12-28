// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/port"

	"dagger/talos-validate/internal/dagger"
)

// The checks that Planted controls, by DAG link.
const (
	releasesCheck = "dag://#TalosValidate.releases"
	portsCheck    = "dag://#TalosValidate.ports"
	patchesCheck  = "dag://#TalosValidate.patches"
	configCheck   = "dag://#TalosValidateClusterTemplate.config"
	fleetCheck    = "dag://#TalosValidateFleet.config"
)

const (
	// plantedTalos is the Talos release planted, and earlierTalos the one before it.
	// They never need to move: what each release holds is fixed.
	plantedTalos = "v1.14.7"
	earlierTalos = "v1.14.6"
	// plantedKubernetes is a release plantedTalos supports, and oldKubernetes one it
	// does not.
	plantedKubernetes = "v1.37.3"
	oldKubernetes     = "v1.20.0"

	plantedPins     = "pins.yaml"
	plantedPort     = "port.go"
	plantedTemplate = "cluster.yaml"
	plantedPatch    = "patch.yaml"
)

// planted is a workspace's files, by their paths.
type planted map[string]string

// directory returns a directory that holds p.
func (p planted) directory() *core.Directory {
	dir := core.NewDirectory()
	for name, contents := range p {
		dir = dir.WithNewFile(name, contents)
	}

	return dir
}

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of Talos that refuses a configuration another way could have a check find
// nothing, which reads as clusters with no problem. So this runs the checks of pins,
// ports, patches, and the configuration of a cluster template and of a fleet over planted
// files: some each must report, one it must pass, and one that must end could not run. It
// does not read the workspace.
//
// It does not control the check that boots a cluster, nor those that try the next Talos
// release, which judge as those of configurations do, at a release that moves. It clones
// the Talos repository, as the checks do, so it fails too when that cannot be reached.
//
// Its receipt examines each check, and finds each control that did not end as it must.
// +check
func (v *TalosValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "talos-validate planted", version, err, slices.Concat(
		releasesControls(v.Releases), portsControls(v.Ports), patchesControls(v.Patches),
		configControls(), fleetControls(),
	)...)
}

// workspaceCheck is a check of a workspace.
type workspaceCheck func(context.Context, *dagger.Workspace) error

// on returns a run of check on the workspace that holds files.
func (check workspaceCheck) on(files planted) func(context.Context) error {
	return func(ctx context.Context) error { return check(ctx, files.directory().AsWorkspace()) }
}

// setPin returns a pin of version, which source sets. The setter is in two parts here,
// so that nothing that reads this repository's pins takes it for one.
func setPin(name, version, source string) string {
	return name + ": " + version + " # kpt-" + "set: ${" + source + "}\n"
}

// clusterPin is the pin of a cluster at plantedTalos.
func clusterPin() string { return setPin("version", plantedTalos, compat.Repo+".git") }

// releasesControls returns the controls of check, which reads the pins of Talos.
func releasesControls(check workspaceCheck) []control.Control {
	const talosctl = "TALOSCTL"

	return []control.Control{
		{
			Check: releasesCheck, Input: "a talosctl older than the cluster",
			Want: outcome.Findings, At: plantedPins, Says: ruleReleaseBehind,
			Run: check.on(planted{
				plantedPins: clusterPin() + setPin(talosctl, "1.14.6-r0", compat.TalosctlPackage),
			}),
		},
		{
			Check: releasesCheck, Input: "a cluster at a branch",
			Want: outcome.Findings, At: plantedPins, Says: rulePinIsNotARelease,
			Run: check.on(planted{
				plantedPins: setPin("version", "main", compat.Repo+".git") +
					setPin("other", plantedTalos, compat.Repo+".git"),
			}),
		},
		{
			Check: releasesCheck, Input: "a talosctl of the cluster's release",
			Want: outcome.Clean, At: plantedPins,
			Run: check.on(planted{
				plantedPins: clusterPin() + setPin(talosctl, "1.14.7-r0", compat.TalosctlPackage),
			}),
		},
		{
			Check: releasesCheck, Input: "a workspace with no pin of Talos",
			Want: outcome.CouldNotRun, Says: "no pin names a release",
			Run: check.on(planted{plantedPins: "planted: true\n"}),
		},
	}
}

// portsControls returns the controls of check, which compares ports with Talos.
func portsControls(check workspaceCheck) []control.Control {
	// Talos's change log differs in each release, and its license in none.
	ports := func(source string) planted {
		return planted{
			plantedPins: clusterPin(),
			plantedPort: "package planted\n\n" + port.Marker + "@" + earlierTalos + "\n// " + source + "\n",
		}
	}

	return []control.Control{
		{
			Check: portsCheck, Input: "a port of a file that changed since",
			Want: outcome.Findings, At: plantedPort, Says: "port-behind-release",
			Run: check.on(ports("CHANGELOG.md")),
		},
		{
			Check: portsCheck, Input: "a port of a file that its release lacks",
			Want: outcome.Findings, At: plantedPort, Says: "mark-names-missing-file",
			Run: check.on(ports("planted.go")),
		},
		{
			Check: portsCheck, Input: "a port of a file that did not change",
			Want: outcome.Clean, At: plantedPort, Run: check.on(ports("LICENSE")),
		},
		{
			Check: portsCheck, Input: "a port, with no pin of Talos",
			Want: outcome.CouldNotRun, Says: "the pins name no Talos release",
			Run: check.on(planted{plantedPort: ports("LICENSE")[plantedPort]}),
		},
	}
}

// clusterOf returns a cluster template at a Kubernetes version, with one patch, which is
// in plantedPatch.
func clusterOf(kubernetes string) string {
	return "kind: Cluster\nname: planted\nkubernetes:\n  version: " + kubernetes +
		"\ntalos:\n  version: " + plantedTalos + "\npatches:\n- file: " + plantedPatch +
		"\n---\nkind: ControlPlane\n---\nkind: Workers\n"
}

// typed is a patch that is one typed document.
const typed = "apiVersion: v1alpha1\nkind: HostnameConfig\nhostname: planted\nauto: \"off\"\n"

// patchesControls returns the controls of check, which reads the patches of templates.
func patchesControls(check workspaceCheck) []control.Control {
	return []control.Control{
		{
			Check: patchesCheck, Input: "a patch with no kind",
			Want: outcome.Findings, At: plantedPatch, Says: rulePatchNotTyped,
			Run: check.on(planted{
				plantedTemplate: clusterOf(plantedKubernetes), plantedPatch: "machine: {}\n",
			}),
		},
		{
			Check: patchesCheck, Input: "a patch that is one typed document",
			Want: outcome.Clean, At: plantedPatch,
			Run: check.on(planted{plantedTemplate: clusterOf(plantedKubernetes), plantedPatch: typed}),
		},
		{
			Check: patchesCheck, Input: "a workspace with no cluster template",
			Want: outcome.CouldNotRun, Says: "omni:templates found nothing",
			Run: check.on(planted{plantedPatch: typed}),
		},
	}
}

// configControls returns the controls of the check of a cluster template's
// configuration.
func configControls() []control.Control {
	on := func(contents, patch string) func(context.Context) error {
		c := &ClusterTemplate{
			Path:   plantedTemplate,
			Source: planted{plantedTemplate: contents, plantedPatch: patch}.directory(),
		}

		return c.Config
	}

	return []control.Control{
		{
			Check: configCheck, Input: "a Kubernetes its Talos does not support",
			Want: outcome.Findings, At: plantedTemplate, Says: ruleKubernetesUnsupported,
			Run: on(clusterOf(oldKubernetes), typed),
		},
		{
			Check: configCheck, Input: "a patch of a kind Talos does not have",
			Want: outcome.Findings, At: plantedTemplate, Says: ruleConfigDoesNotRender,
			Run: on(clusterOf(plantedKubernetes), "apiVersion: v1alpha1\nkind: PlantedConfig\n"),
		},
		{
			Check: configCheck, Input: "a configuration with nothing wrong",
			Want: outcome.Clean, At: plantedTemplate,
			Run: on(clusterOf(plantedKubernetes), typed),
		},
		{
			Check: configCheck, Input: "a template that does not parse",
			Want: outcome.CouldNotRun, Says: plantedTemplate,
			Run: on("kind: Cluster\n---\n[\n", typed),
		},
	}
}

// fleetControls returns the controls of the check of a fleet's configuration.
func fleetControls() []control.Control {
	const (
		root     = "fleet"
		document = root + "/document.yaml"
		unbuilt  = root + "/unbuilt"
		node     = root + "/" + fleet.Rendered + "/controlplane/planted.yaml"
	)

	// nodeOf returns a node's rendered configuration, at a Kubernetes version.
	nodeOf := func(kubernetes string) string {
		return "apiVersion: v1alpha1\nkind: UnattendedInstallConfig\ninstaller:\n" +
			"  image: ghcr.io/siderolabs/installer:" + plantedTalos + "\n---\n" +
			"apiVersion: v1alpha1\nkind: KubeletConfig\n" +
			"image: ghcr.io/siderolabs/kubelet:" + kubernetes + "\n"
	}

	on := func(files planted, unbuilt ...string) func(context.Context) error {
		f := &Fleet{
			Path: root, Source: files.directory(), Documents: []string{document}, Unbuilt: unbuilt,
		}

		return f.Config
	}

	whole := planted{document: typed, node: nodeOf(plantedKubernetes)}

	return []control.Control{
		{
			Check: fleetCheck, Input: "a document with no kind",
			Want: outcome.Findings, At: document, Says: ruleDocumentNotTyped,
			Run: on(planted{document: "machine: {}\n", node: nodeOf(plantedKubernetes)}),
		},
		{
			Check: fleetCheck, Input: "a node whose Talos does not support its Kubernetes",
			Want: outcome.Findings, At: node, Says: ruleKubernetesUnsupported,
			Run: on(planted{document: typed, node: nodeOf(oldKubernetes)}),
		},
		{
			Check: fleetCheck, Input: "a kustomization that nothing builds",
			Want: outcome.Findings, At: unbuilt, Says: ruleUnbuiltKustomization,
			Run: on(whole, unbuilt),
		},
		{
			Check: fleetCheck, Input: "a fleet with nothing wrong",
			Want: outcome.Clean, At: node, Run: on(whole),
		},
		{
			Check: fleetCheck, Input: "a fleet with no node rendered",
			Want: outcome.CouldNotRun, Says: "no node is rendered", Run: on(planted{document: typed}),
		},
	}
}
