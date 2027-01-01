// Package main is a Dagger module that checks the workspace's Talos machine
// configuration with talosctl.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	pathpkg "path"
	"slices"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg/cluster/template"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/types/k8s"
	"github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/config/types/v1alpha1"
	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/semver"

	"dagger.io/dagger/core"

	"dagger/talos-validate/internal/dagger"
	gotool "dagger/talos-validate/internal/dagger/clients/golang"
	"dagger/talos-validate/internal/dagger/clients/talosctl"
	"dagger/talos-validate/internal/dagger/clients/wolfi"
)

const (
	// out is where talosctl gen config writes the machine configs it renders.
	out = "/out"
	// configSubcommand is the subcommand of talosctl gen that renders them.
	configSubcommand = "config"
)

// TalosValidate checks the workspace's Talos machine configuration with
// talosctl.
type TalosValidate struct{}

// clustersFiles is what the checks of each cluster template read: the template
// and its patches, and the integration suite's module, which Boot runs.
var clustersFiles = declaration.Files{
	Collection: template.Templates,
	Inputs:     []string{suite + "/**"},
}

// Clusters returns the workspace's Omni cluster templates, each checked by
// checks of its own that hold only it and the patches it names.
func (*TalosValidate) Clusters(ctx context.Context, ws *dagger.Workspace) (*Clusters, error) {
	paths, root, err := collection.Root(ctx, ws, clustersFiles)
	if err != nil {
		return nil, err
	}

	return &Clusters{Paths: paths, Root: root}, nil
}

// Clusters are the workspace's Omni cluster templates, keyed by path.
// +collection
type Clusters struct {
	// Paths are the templates' paths, relative to the workspace.
	// +keys
	Paths []string
	// Root holds what any template's checks may read.
	Root *dagger.Directory
}

// ClusterTemplate returns the Omni cluster template at path.
// +get
func (c *Clusters) ClusterTemplate(ctx context.Context, path string) (*ClusterTemplate, error) {
	source, err := collection.Source(ctx, c.Root, clustersFiles, path)
	if err != nil {
		return nil, err
	}

	return &ClusterTemplate{Path: path, Source: source}, nil
}

// ClusterTemplate is one Omni cluster template.
type ClusterTemplate struct {
	// Path is the template's path, relative to the workspace.
	Path string
	// Source holds the template, the patches it names and the integration
	// suite's module.
	Source *dagger.Directory
}

// Rules of the receipts of the checks that render and validate machine configs.
const (
	ruleKubernetesUnsupported = "kubernetes-unsupported"
	ruleConfigDoesNotRender   = "config-does-not-render"
	ruleConfigInvalid         = "config-invalid"
	ruleNodePinsNoVersions    = "node-pins-no-versions"
	ruleDocumentNotTyped      = "document-is-not-one-typed-document"
	ruleUnbuiltKustomization  = "unbuilt-kustomization"
)

// Config fails when the cluster template's Talos configuration is invalid.
//
// The template's Talos version must support its Kubernetes version, which only
// that Talos version's compatibility package can say: talosctl validate checks
// it only on a running node. Then talosctl gen config renders a control plane
// and a worker config at those versions, with the cluster, control plane and
// worker patches applied as Omni applies them, and talosctl validate checks
// both for bare metal, warnings treated as errors. Its receipt examines the
// template, and finds at it a Kubernetes version its Talos does not support,
// a config that does not render, and each that talosctl validate refuses.
// +check
func (c *ClusterTemplate) Config(ctx context.Context) error {
	return keep(ctx, "talos-validate clusters config", func(run *sarif.Run) error {
		t, err := c.template(ctx)
		if err != nil {
			return err
		}

		found, err := checkTemplate(ctx, stable(c.Source), c.Path, t)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Path, err)
		}

		// talosctl does not say which files it read.
		outcome.Given(run, outcome.KindFile, c.Path)
		judge(run, found)

		return nil
	})
}

// Next fails when the template's cluster would not survive the next Talos release.
//
// The next release is the newest Talos tag of any kind, betas included, pinned
// in pinned.go with its commit and kept current by the git transformer. talosctl
// is built at that commit, and the template is validated with it as Config
// validates it with the pinned release, at that version: its Kubernetes
// support, and its machine configs, warnings treated as errors. So a
// deprecation or a Kubernetes cap in a coming release fails here before the
// release ships. Its receipt examines the template, and finds at it what the
// next release says is wrong with it.
// A note names the release. It could not run for a template that is for a later one.
// +check
//
//nolint:daggercontrol // judges as Config does, at a release that moves
func (c *ClusterTemplate) Next(ctx context.Context) error {
	return keep(ctx, "talos-validate clusters next", func(run *sarif.Run) error {
		next, commit, _ := strings.Cut(nextTalosctlPin, "@sha1:")

		t, err := c.template(ctx)
		if err != nil {
			return err
		}

		err = notLater(next, c.Path, t.Talos)
		if err != nil {
			return err
		}

		t.Talos = next

		found, err := checkTemplate(ctx, nextTalosctl(commit, c.Source), c.Path, t)
		if err != nil {
			return fmt.Errorf("%s at %s: %w", c.Path, next, err)
		}

		// talosctl does not say which files it read.
		outcome.Given(run, outcome.KindFile, c.Path)
		judge(run, atRelease(next, found))
		noteRelease(run, next)

		return nil
	})
}

// template returns the template, parsed.
func (c *ClusterTemplate) template(ctx context.Context) (*template.Template, error) {
	contents, err := c.Source.File(c.Path).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", c.Path, err)
	}

	t, err := template.Parse(contents)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.Path, err)
	}

	return t, nil
}

// notLater returns an error when running, the Talos release that file is for, is later than next,
// the one this module has as the next: what next says of it is no warning of what is to come.
func notLater(next, file, running string) error {
	version := func(release string) string { return "v" + strings.TrimPrefix(release, "v") }
	if semver.Compare(version(running), version(next)) <= 0 {
		return nil
	}

	return fmt.Errorf("%s is for Talos %s, later than %s, which this module has as the next "+
		"release: use a later version of the module", file, running, next)
}

// noteRelease adds a note to run that says it judged by talos, which a run that finds nothing
// says nowhere else.
func noteRelease(run *sarif.Run, talos string) {
	run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
		WithDescriptor(sarif.NewReportingDescriptorReference().WithID("next-release")).
		WithMessage(sarif.NewTextMessage("judged by Talos " + talos + " as the next release")))
}

// atRelease returns found, each saying that it is so at Talos release talos.
func atRelease(talos string, found []finding) []finding {
	out := slices.Clone(found)
	for i := range out {
		out[i].message = "at " + talos + ": " + out[i].message
	}

	return out
}

// checkTemplate returns, at the template at path, whether its Talos supports
// its Kubernetes, and what talosctl container ctl says of its configs, and why
// it could not tell.
func checkTemplate(
	ctx context.Context, ctl *dagger.Container, path string, t *template.Template,
) ([]finding, error) {
	refusal, err := supported(ctx, t.Talos, t.Kubernetes)
	if err != nil {
		return nil, err
	}

	var found []finding
	if refusal != "" {
		found = append(found, finding{path, ruleKubernetesUnsupported, refusal})
	}

	rendered, err := validate(ctx, ctl, path, t)
	if err != nil {
		return nil, err
	}

	return append(found, rendered...), nil
}

// supported returns why Talos version talos does not support Kubernetes
// version kubernetes, or "" when it does, and why it could not tell.
// talosctl validate cannot tell: it checks compatibility only on a running
// node, against that node's Talos. This asks the compatibility package of the
// template's own Talos version instead.
func supported(ctx context.Context, talos, kubernetes string) (refusal string, err error) {
	tree := core.Git(compat.Repo).Tag(talos).Tree().
		WithNewFile(pathpkg.Join(compat.Machinery, compat.Dir, "main.go"), compat.CheckProgram)
	bin := pathpkg.Join("/out", pathpkg.Base(compat.Dir))
	file := gotool.New(gotool.GolangOpts{Source: tree}).
		WithWorkDir(compat.Machinery).
		Build().
		WithExec([]string{"-o", bin, "./" + compat.Dir}).
		Container().
		File(bin)
	checked := wolfi.New().Container().
		WithFile("/usr/local/bin/kubernetes-compat", file).
		WithExec([]string{"kubernetes-compat", talos, kubernetes},
			dagger.ContainerWithExecOpts{Expect: core.ReturnTypeAny})

	return refused(ctx, checked)
}

// refused runs the exec ctr queues, and returns what it said when it refused what
// it was given, or "", and why it could not run.
func refused(ctx context.Context, ctr *dagger.Container) (said string, err error) {
	code, err := ctr.ExitCode(ctx)
	if err != nil {
		return "", err
	}

	stderr, err := ctr.Stderr(ctx)
	if err != nil {
		return "", err
	}

	return refusalOf(code, stderr)
}

// refusedExitCode is the status talosctl, and compat's program, exit with when
// they refuse what they are given.
const refusedExitCode = 1

// refusalOf returns what a step that exited with code said on stderr when it
// refused what it was given, or its status when it said nothing, and "" when it
// accepted it. Any other status could not run, as one that crashed or was killed.
func refusalOf(code int, stderr string) (said string, err error) {
	said, status := strings.TrimSpace(stderr), fmt.Sprintf("exited %d", code)

	switch {
	case code == 0:
		return "", nil
	case code != refusedExitCode:
		return "", fmt.Errorf("%s, which is no refusal: %s", status, cmp.Or(said, "it said nothing"))
	}

	return cmp.Or(said, status), nil
}

// patchesFiles is what Patches reads: the YAML, the cluster templates
// and their patches among it, and .gitattributes, which says which is
// generated.
var patchesFiles = declaration.Files{
	Inputs: []string{template.Files, declaration.AttributesFiles},
}

// rulePatchNotTyped is the rule of a patch that is not one typed document.
const rulePatchNotTyped = "patch-is-not-one-typed-document"

// Patches fails when a Talos config patch is not a single typed document.
//
// Talos 1.14 deprecates nearly every field of the legacy v1alpha1 config in
// favor of typed documents, such as TimeSyncConfig or KubeletConfig, but
// talosctl validate does not warn about them. So a patch must have an
// apiVersion and a kind, and one document per patch keeps each one small and
// its purpose obvious. Its receipt examines each cluster template and each
// patch file it names, and finds each patch that is not one typed document, at
// its file, or at its template when it is inline. A workspace with no cluster
// template examined nothing, which could not run.
// +check
func (*TalosValidate) Patches(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "talos-validate patches", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, patchesFiles)
		if err != nil {
			return err
		}

		return patches(ctx, src, run)
	})
}

// patches fills run with each cluster template of src and each patch file it
// names, and each patch that is not one typed document, and returns why it
// could not run, if it could not.
func patches(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	templates, err := clusterTemplates(ctx, src)
	if err != nil {
		return err
	}

	read := func(file string) (string, error) { return src.File(file).Contents(ctx) }

	var (
		examined []string
		found    []finding
	)

	for path, t := range templates {
		files, typed, err := typedPatches(path, t, read)
		if err != nil {
			return err
		}

		examined = append(examined, files...)
		found = append(found, typed...)
	}

	outcome.Reported(run, outcome.KindFile, examined...)
	judge(run, found)

	return nil
}

// typedPatches returns the template at path and each patch file of t, which
// read reads, and a finding for each patch of t that is not one typed
// document, at its file, or at the template when it is inline.
func typedPatches(
	path string, t *template.Template, read func(file string) (string, error),
) (examined []string, found []finding, err error) {
	examined = []string{path}

	all := slices.Concat(t.Cluster, t.ControlPlane, t.Workers)
	for i := range all {
		p := &all[i]

		file, label := path, fmt.Sprintf("inline patch %q ", p.Name)

		var contents string

		if p.File != "" {
			file, label = pathpkg.Join(pathpkg.Dir(path), p.File), ""
			examined = append(examined, file)

			if contents, err = read(file); err != nil {
				return nil, nil, fmt.Errorf("%s: read patch: %w", file, err)
			}
		} else {
			var raw bytes.Buffer
			if err = yaml.NewEncoder(&raw).Encode(&p.Inline); err != nil {
				return nil, nil, fmt.Errorf("%s: %s: %w", path, strings.TrimSpace(label), err)
			}

			contents = raw.String()
		}

		if terr := typedDocument(contents); terr != nil {
			found = append(found, finding{file, rulePatchNotTyped, label + terr.Error()})
		}
	}

	return examined, found, nil
}

// fleetsFiles is what the checks of each fleet read: everything below its
// root, and the documents its nodes reach elsewhere.
var fleetsFiles = declaration.Files{Collection: fleet.Roots}

// Fleets returns the workspace's Talos fleets, each checked by checks of its
// own that hold only what is below its root and what its nodes reach.
func (*TalosValidate) Fleets(ctx context.Context, ws *dagger.Workspace) (*Fleets, error) {
	roots, root, err := collection.Root(ctx, ws, fleetsFiles)
	if err != nil {
		return nil, err
	}

	return &Fleets{Roots: roots, Root: root}, nil
}

// Fleets are the workspace's Talos fleets, keyed by root.
// +collection
type Fleets struct {
	// Roots are the fleets' root directories, relative to the workspace.
	// +keys
	Roots []string
	// Root holds what any fleet's checks may read, and every kustomization of
	// the workspace.
	Root *dagger.Directory
}

// Fleet returns the Talos fleet at root.
//
// What builds a kustomization below the root may lie anywhere in the
// workspace, so the fleet is given which documents its nodes reach and which of
// its kustomizations nothing builds, not what tells them.
// +get
func (f *Fleets) Fleet(ctx context.Context, root string) (*Fleet, error) {
	source, err := collection.Source(ctx, f.Root, fleetsFiles, root)
	if err != nil {
		return nil, err
	}

	all, err := fleet.Find(ctx, f.Root)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(all, func(one fleet.Fleet) bool { return one.Root == root })
	if at < 0 {
		return nil, fmt.Errorf("no Talos fleet is at %s", root)
	}

	return &Fleet{
		Path: root, Source: source, Documents: all[at].Documents, Unbuilt: all[at].Unbuilt,
	}, nil
}

// Fleet is one Talos fleet.
type Fleet struct {
	// Path is the fleet's root directory, relative to the workspace.
	Path string
	// Source holds everything below the fleet's root, and Documents.
	Source *dagger.Directory
	// Documents are the files the fleet's nodes reach as Talos documents,
	// relative to the workspace.
	Documents []string
	// Unbuilt are the directories of the fleet's kustomizations that nothing
	// builds.
	Unbuilt []string
}

// Config fails when a node's configuration is invalid, or nothing builds a kustomization.
//
// Each document a node's kustomization reaches, below the root or elsewhere,
// must be one typed document, as Patches requires of a cluster template's
// patches, or one that sets machine.type, a node's role, and nothing else,
// since Talos has no typed document for it. A YAML file no node reaches is no
// document of the fleet's. Each node's configuration, rendered by
// talos-transform/render, must pin a Talos version that supports its
// Kubernetes version, read from its installer and kubelet images. And talosctl
// gen config, for the node's role with that configuration as the patch, must
// give a machine config that talosctl validate --strict passes for bare metal.
//
// kustomize alone does not build a fleet: each of its nodes is built by
// rendering it. A kustomization below the fleet's root that no other includes
// and that is no node is then built by nothing, and what it says reaches no
// machine, so it fails. Below a fleet at the workspace's root none is, since
// kustomize-validate builds every kustomization there but the fleet's nodes.
//
// Its receipt examines each document, each node's configuration and
// each kustomization nothing builds, and finds at each what is wrong with it.
// +check
func (f *Fleet) Config(ctx context.Context) error {
	return keep(ctx, "talos-validate fleets config", func(run *sarif.Run) error {
		found, err := fleetDocuments(ctx, f.Source, f.Documents)
		if err != nil {
			return err
		}

		for _, dir := range f.Unbuilt {
			found = append(found, finding{
				dir, ruleUnbuiltKustomization,
				"no node of its Talos fleet builds on it, so nothing builds it",
			})
		}

		nodes, judged, err := f.nodes(ctx, stable(f.Source), "")
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, f.Documents...)
		outcome.Reported(run, outcome.KindDirectory, f.Unbuilt...)
		// talosctl does not say which files it read.
		outcome.Given(run, outcome.KindFile, nodes...)
		judge(run, append(found, judged...))

		return nil
	})
}

// Next fails when the fleet's nodes would not survive the next Talos release.
//
// The next release is the one the clusters' Next validates each template with,
// and each node is validated with its talosctl as Config validates it with the
// pinned release, at that version. Its receipt examines each node's
// configuration, and finds at each what the next release says is wrong with
// it. A note names the release. It could not run for a node that is at a later one.
// +check
//
//nolint:daggercontrol // judges as Config does, at a release that moves
func (f *Fleet) Next(ctx context.Context) error {
	return keep(ctx, "talos-validate fleets next", func(run *sarif.Run) error {
		next, commit, _ := strings.Cut(nextTalosctlPin, "@sha1:")

		nodes, found, err := f.nodes(ctx, nextTalosctl(commit, f.Source), next)
		if err != nil {
			return fmt.Errorf("at %s: %w", next, err)
		}

		// talosctl does not say which files it read.
		outcome.Given(run, outcome.KindFile, nodes...)
		judge(run, atRelease(next, found))
		noteRelease(run, next)

		return nil
	})
}

// nodes returns the rendered configuration of each of the fleet's nodes, and
// what talosctl container ctl says is wrong with each, at the Talos version the
// node pins or, when it is set, at talos instead. A fleet with no node
// rendered examined nothing, which could not run.
func (f *Fleet) nodes(
	ctx context.Context, ctl *dagger.Container, talos string,
) (examined []string, found []finding, err error) {
	at := fleet.Fleet{Root: f.Path}

	for _, role := range fleet.Roles {
		rendered, err := at.RenderedFiles(ctx, f.Source, role)
		if err != nil {
			return nil, nil, err
		}

		for _, file := range rendered {
			examined = append(examined, file)

			judged, err := validateNode(
				ctx, f.Source, ctl, talos, pathpkg.Base(f.Path), role, file)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", file, err)
			}

			found = append(found, judged...)
		}
	}

	if len(examined) == 0 {
		return nil, nil, fmt.Errorf(
			"%s: no node is rendered; talos-transform/render renders them", f.Path)
	}

	return examined, found, nil
}

// fleetDocuments returns a finding for each of documents, a fleet's, in src,
// that is not one typed document and does not set a node's role alone.
func fleetDocuments(
	ctx context.Context, src *dagger.Directory, documents []string,
) ([]finding, error) {
	var found []finding

	for _, file := range documents {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		if terr := fleetDocument(contents); terr != nil {
			found = append(found, finding{file, ruleDocumentNotTyped, terr.Error()})
		}
	}

	return found, nil
}

// validateNode returns what is wrong with the rendered configuration of one
// node of a fleet, as talosctl container ctl sees it at the Talos version the
// node pins or, when it is set, at talos instead, and why it could not tell, as
// when the node pins a later version than that.
func validateNode(
	ctx context.Context, src *dagger.Directory, ctl *dagger.Container,
	talos, cluster, role, file string,
) ([]finding, error) {
	contents, err := src.File(file).Contents(ctx)
	if err != nil {
		return nil, err
	}

	pinned, kubernetes, unpinned := nodeVersions(file, contents)
	if unpinned != nil {
		return unpinned, nil
	}

	if talos != "" {
		err = notLater(talos, file, pinned)
		if err != nil {
			return nil, err
		}
	}

	talos = cmp.Or(talos, pinned)

	var found []finding

	refusal, err := supported(ctx, talos, kubernetes)
	if err != nil {
		return nil, err
	}

	if refusal != "" {
		found = append(found, finding{file, ruleKubernetesUnsupported, refusal})
	}

	endpoint, err := clusterEndpoint(ctx, cluster+".invalid")
	if err != nil {
		return nil, err
	}

	config := pathpkg.Join(out, role+".yaml")
	rendered := ctl.WithExec([]string{
		"gen", configSubcommand, cluster, endpoint,
		"--talos-version", talos,
		"--kubernetes-version", strings.TrimPrefix(kubernetes, "v"),
		"--output-types", role,
		"--output", config,
		"--with-docs=false",
		"--with-examples=false",
		"--config-patch", "@" + file,
	}, dagger.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny})

	judged, err := renderedValid(ctx, rendered, file, config)
	if err != nil {
		return nil, err
	}

	return append(found, judged...), nil
}

// nodeVersions returns the Talos and Kubernetes versions the rendered
// configuration of the node at file pins, or a finding there when it pins
// either not.
func nodeVersions(file, contents string) (talos, kubernetes string, unpinned []finding) {
	talos, kubernetes, err := versions(contents)
	if err != nil {
		return "", "", []finding{{file, ruleNodePinsNoVersions, err.Error()}}
	}

	return talos, kubernetes, nil
}

// versions returns the Talos and Kubernetes versions a node's rendered
// configuration pins: the tags of its installer and kubelet images.
func versions(contents string) (talos, kubernetes string, err error) {
	cfg, err := configloader.NewFromBytes([]byte(contents), configloader.WithNoValidation())
	if err != nil {
		return "", "", fmt.Errorf("load the configuration: %w", err)
	}

	for _, doc := range cfg.Documents() {
		switch doc := doc.(type) {
		case *runtime.UnattendedInstallConfigV1Alpha1:
			talos = tag(doc.InstallerImage())
		case *k8s.KubeletConfigV1Alpha1:
			kubernetes = tag(doc.Image())
		}
	}

	if talos == "" {
		return "", "", errors.New(
			"no UnattendedInstallConfig with a tagged installer image pins the Talos version")
	}

	if kubernetes == "" {
		return "", "", errors.New("no KubeletConfig with a tagged image pins the Kubernetes version")
	}

	return talos, kubernetes, nil
}

// tag returns the tag of image reference ref, or "" when it names none or is
// not a reference. A reference by tag and digest parses as a digest, which
// keeps no tag, so its tag is parsed from the reference without the digest.
func tag(ref string) string {
	if d, err := name.NewDigest(ref); err == nil {
		ref = strings.TrimSuffix(ref, "@"+d.DigestStr())
	}

	t, err := name.NewTag(ref, name.WithDefaultTag(""))
	if err != nil {
		return ""
	}

	return t.TagStr()
}

// fleetDocument fails unless contents is one typed document, as typedDocument
// requires, or one that sets a node's role and nothing else.
func fleetDocument(contents string) error {
	besides, ok := fleet.BesidesRole(contents)
	if !ok {
		return typedDocument(contents)
	}

	if len(besides) > 0 {
		return fmt.Errorf("sets %s besides machine.type, a node's role, which alone has no typed "+
			"document; use one, such as TimeSyncConfig or KubeletConfig, for each of the rest",
			strings.Join(besides, " and "))
	}

	return nil
}

// typedDocument fails unless contents is exactly one Talos config document
// with an apiVersion and a kind, as Talos's own config loader reads it.
func typedDocument(contents string) error {
	cfg, err := configloader.NewFromBytes([]byte(contents), configloader.WithNoValidation())
	if errors.Is(err, configloader.ErrNoConfig) {
		return errors.New("has 0 documents; put each in a patch of its own")
	}

	if err != nil {
		return fmt.Errorf("read the document: %w", err)
	}

	docs := cfg.Documents()
	for n, doc := range docs {
		if _, legacy := doc.(*v1alpha1.Config); legacy {
			return fmt.Errorf("document %d is a legacy v1alpha1 patch; use a typed config document, "+
				"such as TimeSyncConfig or KubeletConfig, with an apiVersion and a kind", n+1)
		}
	}

	if len(docs) != 1 {
		return fmt.Errorf("has %d documents; put each in a patch of its own", len(docs))
	}

	return nil
}

// stable returns the workspace's pinned talosctl, with src mounted as its
// working directory.
func stable(src *dagger.Directory) *dagger.Container {
	return talosctl.New(talosctl.TalosctlOpts{Source: src}).Ctr()
}

// nextTalosctl builds talosctl at commit, the next release's, as the talosctl
// module builds the pinned one, with src mounted as its working directory.
func nextTalosctl(commit string, src *dagger.Directory) *dagger.Container {
	const bin = "/usr/local/bin/talosctl"

	file := gotool.New(gotool.GolangOpts{Source: core.Git(compat.Repo).Commit(commit).Tree()}).
		Build().
		WithExec([]string{"-o", "/out/talosctl", "./cmd/talosctl"}).
		Container().
		File("/out/talosctl")

	return wolfi.New().Container().
		WithFile(bin, file).
		WithEntrypoint([]string{bin}).
		WithMountedDirectory("/mnt", src).
		WithWorkdir("/mnt")
}

// validate returns, at the template at path, whether its control plane and
// worker configs render with talosctl container ctl, and what talosctl
// validate says of each, and why it could not tell.
func validate(
	ctx context.Context, ctl *dagger.Container, path string, t *template.Template,
) ([]finding, error) {
	endpoint, err := clusterEndpoint(ctx, t.Name+".invalid")
	if err != nil {
		return nil, err
	}

	rendered, err := render(ctl, path, t, endpoint, core.ReturnTypeAny)
	if err != nil {
		return nil, err
	}

	return renderedValid(ctx, rendered, path,
		pathpkg.Join(out, "controlplane.yaml"), pathpkg.Join(out, "worker.yaml"))
}

// renderedValid returns, at file, a finding when the talosctl gen config that
// rendered queues did not render, or one for each of configs that talosctl
// validate refuses, and why it could not tell.
func renderedValid(
	ctx context.Context, rendered *dagger.Container, file string, configs ...string,
) ([]finding, error) {
	said, err := refused(ctx, rendered)
	if err != nil {
		return nil, err
	}

	if said != "" {
		return []finding{{file, ruleConfigDoesNotRender, said}}, nil
	}

	var found []finding

	for _, config := range configs {
		refusal, err := refused(ctx, rendered.WithExec([]string{
			"validate", "--config", config, "--mode", "metal", "--strict",
		}, dagger.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny}))
		if err != nil {
			return nil, err
		}

		if refusal != "" {
			found = append(found, finding{
				file, ruleConfigInvalid,
				pathpkg.Base(config) + ": " + refusal,
			})
		}
	}

	return found, nil
}

// render renders a template's control plane and worker configs, and its
// talosconfig, into out with talosctl gen config, at the template's versions,
// for a cluster whose Kubernetes API is endpoint. The cluster, control plane
// and worker patches apply as Omni applies them, then extra, files in ctl, to
// every node.
func render(
	ctl *dagger.Container, path string, t *template.Template, endpoint string,
	expect core.ReturnType, extra ...string,
) (*dagger.Container, error) {
	if t.MachinePatches {
		return nil, errors.New("a Machine document has patches, which this check does not render")
	}

	ctr := ctl

	args := []string{
		"gen", configSubcommand, t.Name, endpoint,
		"--talos-version", t.Talos,
		"--kubernetes-version", strings.TrimPrefix(t.Kubernetes, "v"),
		"--output-types", "controlplane,worker,talosconfig",
		"--output", out,
		"--with-docs=false",
		"--with-examples=false",
	}
	for _, role := range []struct {
		flag    string
		patches []template.Patch
	}{
		{"--config-patch", t.Cluster},
		{"--config-patch-control-plane", t.ControlPlane},
		{"--config-patch-worker", t.Workers},
	} {
		flag := role.flag
		for i := range role.patches {
			p := &role.patches[i]

			file := pathpkg.Join(pathpkg.Dir(path), p.File)
			if p.File == "" {
				// An inline patch is written out next to the rendered configs.
				var raw bytes.Buffer

				enc := yaml.NewEncoder(&raw)
				if err := enc.Encode(&p.Inline); err != nil {
					return nil, fmt.Errorf("encode inline patch %q: %w", p.Name, err)
				}

				file = pathpkg.Join("/patches", strings.TrimPrefix(flag, "--")+"-"+strconv.Itoa(i)+".yaml")
				ctr = ctr.WithNewFile(file, raw.String())
			}

			args = append(args, flag, "@"+file)
		}
	}

	for _, file := range extra {
		args = append(args, "--config-patch", "@"+file)
	}

	return ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true, Expect: expect}), nil
}

// clusterTemplates returns the Omni cluster templates in src, as
// template.Find finds them among the YAML no generator writes, by path
// and parsed, in the order of their paths, so a check reports its errors in
// the same order every run.
func clusterTemplates(
	ctx context.Context, src *dagger.Directory,
) (iter.Seq2[string, *template.Template], error) {
	paths, err := attributesdirectory.AuthoredYAML(ctx, src)
	if err != nil {
		return nil, err
	}

	files, err := template.Find(ctx, src, paths)
	if err != nil {
		return nil, err
	}

	templates := map[string]*template.Template{}

	for _, f := range files {
		t, err := template.Parse(f.Contents)
		if errors.Is(err, template.ErrNotTemplate) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}

		templates[f.Path] = t
	}

	return func(yield func(string, *template.Template) bool) {
		for _, path := range slices.Sorted(maps.Keys(templates)) {
			if !yield(path, templates[path]) {
				return
			}
		}
	}, nil
}
