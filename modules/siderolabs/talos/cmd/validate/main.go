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

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg/cluster/template"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/types/k8s"
	"github.com/siderolabs/talos/pkg/machinery/config/types/runtime"
	"github.com/siderolabs/talos/pkg/machinery/config/types/v1alpha1"
	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"dagger/talos-validate/internal/dagger"
	gotool "dagger/talos-validate/internal/dagger/clients/golang"
	"dagger/talos-validate/internal/dagger/clients/talosctl"
	"dagger/talos-validate/internal/dagger/clients/wolfi"
)

const (
	// out is where talosctl gen config writes the machine configs it renders.
	out = "/out"
	// nextSetter names the Transformer that pins the next Talos release in
	// env.yaml: Talos's repository, with a qualifier for its second policy.
	nextSetter = "https://github.com/siderolabs/talos.git?next"
)

// TalosValidate checks the workspace's Talos machine configuration with
// talosctl.
type TalosValidate struct{}

// clustersFiles is what Clusters reads: the cluster templates and their
// patches, and .gitattributes, which says which is generated.
var clustersFiles = declaration.Files{
	Inputs: []string{template.Files, declaration.Attributes},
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

// Clusters fails when an Omni cluster template's Talos configuration is invalid.
//
// For each template, the template's Talos version must support its Kubernetes
// version, which only that Talos version's compatibility package can say:
// talosctl validate checks it only on a running node. Then talosctl gen config
// renders a control plane and a worker config at those versions, with the
// cluster, control plane and worker patches applied as Omni applies them, and
// talosctl validate checks both for bare metal, warnings treated as errors.
// Its receipt examines each template, and finds at it each Kubernetes version
// its Talos does not support, each config that does not render, and each that
// talosctl validate refuses. A workspace with no template examined nothing,
// which could not run.
// +check
func (*TalosValidate) Clusters(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "talos-validate clusters", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, clustersFiles)
		if err != nil {
			return err
		}

		templates, err := clusterTemplates(ctx, src)
		if err != nil {
			return err
		}

		var (
			examined []string
			found    []finding
		)

		for path, t := range templates {
			examined = append(examined, path)

			judged, err := checkTemplate(ctx, stable(src), path, t)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}

			found = append(found, judged...)
		}

		// talosctl does not say which files it read.
		outcome.Given(run, outcome.KindFile, examined...)
		judge(run, found)

		return nil
	})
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

// refused runs the exec ctr queues, and returns what it said when it exited
// with any status but 0, or "", and why it could not run.
func refused(ctx context.Context, ctr *dagger.Container) (said string, err error) {
	code, err := ctr.ExitCode(ctx)
	if err != nil || code == 0 {
		return "", err
	}

	stderr, err := ctr.Stderr(ctx)
	if err != nil {
		return "", err
	}

	return saying(code, stderr), nil
}

// saying returns what a step that exited with code said on stderr, or its
// status when it said nothing.
func saying(code int, stderr string) string {
	if said := strings.TrimSpace(stderr); said != "" {
		return said
	}

	return fmt.Sprintf("exited %d", code)
}

// patchesFiles is what Patches reads: the YAML, the cluster templates
// and their patches among it, and .gitattributes, which says which is
// generated.
var patchesFiles = declaration.Files{
	Inputs: []string{template.Files, declaration.Attributes},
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

// fleetsFiles is what Fleets reads: each fleet's documents and rendered nodes,
// and every kustomization and what it builds from, since a kustomization
// anywhere may build on one below a fleet's root.
var fleetsFiles = declaration.Files{Inputs: []string{fleet.Files, kustomization.References}}

// Fleets fails when a fleet's node has an invalid configuration, or a kustomization nothing builds.
//
// Each source document must be one typed document, as Patches requires of a
// cluster template's patches; its kustomizations and Image Factory schematics
// are not Talos documents. Each node's configuration, rendered by
// talos-transform/render, must pin a Talos version that supports its
// Kubernetes version, read from its installer and kubelet images. And talosctl
// gen config, for the node's role with that configuration as the patch, must
// give a machine config that talosctl validate --strict passes for bare metal.
//
// kustomize alone does not build a fleet: each of its nodes is built by
// rendering it. A kustomization below a fleet's root that no other includes
// and that is no node is then built by nothing, and what it says reaches no
// machine, so it fails. Below a fleet at the workspace's root none is, since
// kustomize-validate builds every kustomization there but the fleet's nodes.
//
// Its receipt examines each source document, each node's configuration and
// each kustomization nothing builds, and finds at each what is wrong with it.
// A workspace with no fleet examined nothing, which could not run.
// +check
func (*TalosValidate) Fleets(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "talos-validate fleets", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, fleetsFiles)
		if err != nil {
			return err
		}

		return fleets(ctx, src, run)
	})
}

// fleets fills run with each fleet of src's source documents and nodes, and
// what is wrong with each, and returns why it could not run, if it could not.
func fleets(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	all, err := fleet.Find(ctx, src)
	if err != nil {
		return err
	}

	var (
		documents, unbuilt, nodes []string
		found                     []finding
	)

	for _, f := range all {
		read, typed, err := fleetDocuments(ctx, src, f.Root)
		if err != nil {
			return err
		}

		documents = append(documents, read...)
		found = append(found, typed...)

		for _, dir := range f.Unbuilt {
			unbuilt = append(unbuilt, dir)
			found = append(found, finding{
				dir, ruleUnbuiltKustomization,
				"no node of its Talos fleet builds on it, so nothing builds it",
			})
		}

		for _, role := range fleet.Roles {
			rendered, err := f.RenderedFiles(ctx, src, role)
			if err != nil {
				return err
			}

			for _, file := range rendered {
				nodes = append(nodes, file)

				judged, err := validateNode(ctx, src, stable(src), "", pathpkg.Base(f.Root), role, file)
				if err != nil {
					return fmt.Errorf("%s: %w", file, err)
				}

				found = append(found, judged...)
			}
		}
	}

	outcome.Reported(run, outcome.KindFile, documents...)
	outcome.Reported(run, outcome.KindDirectory, unbuilt...)
	// talosctl does not say which files it read.
	outcome.Given(run, outcome.KindFile, nodes...)
	judge(run, found)

	return nil
}

// fleetDocuments returns the Talos documents of the fleet at root, and a
// finding for each that is not one typed document.
func fleetDocuments(
	ctx context.Context, src *dagger.Directory, root string,
) (examined []string, found []finding, err error) {
	sources, err := src.Directory(root).WithoutDirectory(fleet.Rendered).Glob(ctx, "**/*.yaml")
	if err != nil {
		return nil, nil, fmt.Errorf("%s: find documents: %w", root, err)
	}

	for _, doc := range sources {
		file := pathpkg.Join(root, doc)

		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", file, err)
		}

		if !fleet.Document(file, contents) {
			continue
		}

		examined = append(examined, file)

		if terr := typedDocument(contents); terr != nil {
			found = append(found, finding{file, ruleDocumentNotTyped, terr.Error()})
		}
	}

	return examined, found, nil
}

// validateNode returns what is wrong with the rendered configuration of one
// node of a fleet, as talosctl container ctl sees it at the Talos version the
// node pins or, when it is set, at talos instead, and why it could not tell.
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
		"gen", "config", cluster, endpoint,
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

// typedDocument fails unless contents is exactly one Talos config document
// with an apiVersion and a kind, as Talos's own config loader reads it.
func typedDocument(contents string) error {
	cfg, err := configloader.NewFromBytes([]byte(contents), configloader.WithNoValidation())
	if errors.Is(err, configloader.ErrNoConfig) {
		return errors.New("has 0 documents; put each in a patch of its own")
	}

	if err != nil {
		return err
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

// nextFiles is what Next reads: the cluster templates, their patches and the
// fleets, of which a workspace may hold only one kind, and .gitattributes,
// which says which is generated.
var nextFiles = declaration.Files{
	AnyInput: true,
	Inputs:   []string{template.Files, fleet.Files, declaration.Attributes},
}

// Next fails when a cluster would not survive the next Talos release.
//
// The next release is the newest Talos tag of any kind, betas included, pinned
// in env.yaml with its commit and kept current by the git transformer. talosctl
// is built at that commit, and every Omni cluster template and Talos fleet is
// validated with it as Clusters and Fleets validate them with the pinned
// release, at that version: its Kubernetes support, and its machine configs,
// warnings treated as errors. So a deprecation or a Kubernetes cap in a coming
// release fails here before the release ships. Its receipt examines each
// template and each fleet node, and finds at each what the next release says is
// wrong with it. A workspace with neither examined nothing, which could not
// run.
// +check
func (*TalosValidate) Next(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "talos-validate next", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, nextFiles)
		if err != nil {
			return err
		}

		return nextRelease(ctx, src, run)
	})
}

// nextRelease fills run with each template and fleet node of src, and what the
// next Talos release says is wrong with each, and returns why it could not
// run, if it could not.
func nextRelease(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	next, commit, err := pinnedCommit(nextSetter)
	if err != nil {
		return err
	}

	ctl := nextTalosctl(commit, src)

	templates, err := clusterTemplates(ctx, src)
	if err != nil {
		return err
	}

	var (
		examined []string
		found    []finding
	)

	for path, t := range templates {
		examined = append(examined, path)

		at := *t
		at.Talos = next

		judged, templateErr := checkTemplate(ctx, ctl, path, &at)
		if templateErr != nil {
			return fmt.Errorf("%s at %s: %w", path, next, templateErr)
		}

		found = append(found, judged...)
	}

	all, err := fleet.Find(ctx, src)
	if err != nil {
		return err
	}

	for _, f := range all {
		for _, role := range fleet.Roles {
			nodes, err := f.RenderedFiles(ctx, src, role)
			if err != nil {
				return err
			}

			for _, file := range nodes {
				examined = append(examined, file)

				judged, err := validateNode(ctx, src, ctl, next, pathpkg.Base(f.Root), role, file)
				if err != nil {
					return fmt.Errorf("%s at %s: %w", file, next, err)
				}

				found = append(found, judged...)
			}
		}
	}

	for i := range found {
		found[i].message = "at " + next + ": " + found[i].message
	}

	// talosctl does not say which files it read.
	outcome.Given(run, outcome.KindFile, examined...)
	judge(run, found)

	return nil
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
	refusal, err := refused(ctx, rendered)
	if err != nil {
		return nil, err
	}

	if refusal != "" {
		return []finding{{file, ruleConfigDoesNotRender, refusal}}, nil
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
		"gen", "config", t.Name, endpoint,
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
