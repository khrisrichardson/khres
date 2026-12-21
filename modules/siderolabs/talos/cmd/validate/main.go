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

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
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

// Clusters fails when an Omni cluster template's Talos configuration is invalid.
//
// For each template, the template's Talos version must support its Kubernetes
// version, which only that Talos version's compatibility package can say:
// talosctl validate checks it only on a running node. Then talosctl gen config
// renders a control plane and a worker config at those versions, with the
// cluster, control plane and worker patches applied as Omni applies them, and
// talosctl validate checks both for bare metal, warnings treated as errors.
// +check
func (*TalosValidate) Clusters(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, clustersFiles)
	if err != nil {
		return err
	}

	templates, err := clusterTemplates(ctx, src)
	if err != nil {
		return err
	}

	var errs []error

	for path, t := range templates {
		if err := supported(ctx, t.Talos, t.Kubernetes); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, declaration.Explain(err)))
		}

		if err := validate(ctx, stable(src), path, t); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, declaration.Explain(err)))
		}
	}

	return errors.Join(errs...)
}

// supported fails when Talos version talos does not support Kubernetes version
// kubernetes. talosctl validate cannot tell: it checks compatibility
// only on a running node, against that node's Talos. This asks the
// compatibility package of the template's own Talos version instead.
func supported(ctx context.Context, talos, kubernetes string) error {
	tree := core.Git(compat.Repo).Tag(talos).Tree().
		WithNewFile(pathpkg.Join(compat.Machinery, compat.Dir, "main.go"), compat.CheckProgram)
	bin := pathpkg.Join("/out", pathpkg.Base(compat.Dir))
	file := gotool.New(gotool.GolangOpts{Source: tree}).
		WithWorkDir(compat.Machinery).
		Build().
		WithExec([]string{"-o", bin, "./" + compat.Dir}).
		Container().
		File(bin)
	_, err := wolfi.New().Container().
		WithFile("/usr/local/bin/kubernetes-compat", file).
		WithExec([]string{"kubernetes-compat", talos, kubernetes}).
		Sync(ctx)

	return err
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

	judge(run, examined, found)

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

// fleetsFiles is what Fleets reads: each fleet's documents and rendered nodes.
var fleetsFiles = declaration.Files{Inputs: []string{fleet.Files}}

// Fleets fails when a node of a Talos fleet has an invalid configuration.
//
// Each source document must be one typed document, as Patches requires of a
// cluster template's patches; its kustomizations and Image Factory schematics
// are not Talos documents. Each node's configuration, rendered by
// talos-transform/render, must pin a Talos version that supports its
// Kubernetes version, read from its installer and kubelet images. And talosctl
// gen config, for the node's role with that configuration as the patch, must
// give a machine config that talosctl validate --strict passes for bare metal.
// +check
func (*TalosValidate) Fleets(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, fleetsFiles)
	if err != nil {
		return err
	}

	fleets, err := fleet.Find(ctx, src)
	if err != nil {
		return err
	}

	var errs []error

	for _, f := range fleets {
		root := f.Root

		sources, err := src.Directory(root).WithoutDirectory(fleet.Rendered).Glob(ctx, "**/*.yaml")
		if err != nil {
			return fmt.Errorf("%s: find documents: %w", root, err)
		}

		for _, doc := range sources {
			file := pathpkg.Join(root, doc)

			contents, err := src.File(file).Contents(ctx)
			if err != nil {
				return fmt.Errorf("read %s: %w", file, err)
			}

			if !fleet.Document(file, contents) {
				continue
			}

			if err := typedDocument(contents); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", file, err))
			}
		}

		for _, role := range fleet.Roles {
			nodes, err := f.RenderedFiles(ctx, src, role)
			if err != nil {
				return err
			}

			for _, file := range nodes {
				verr := validateNode(ctx, src, stable(src), "", pathpkg.Base(root), role, file)
				if verr != nil {
					errs = append(errs, fmt.Errorf("%s: %w", file, declaration.Explain(verr)))
				}
			}
		}
	}

	return errors.Join(errs...)
}

// validateNode checks the rendered configuration of one node of a fleet with
// talosctl container ctl, at the Talos version the node pins or, when it is
// set, at talos instead.
func validateNode(
	ctx context.Context, src *dagger.Directory, ctl *dagger.Container,
	talos, cluster, role, file string,
) error {
	contents, err := src.File(file).Contents(ctx)
	if err != nil {
		return err
	}

	pinned, kubernetes, err := versions(contents)
	if err != nil {
		return err
	}

	talos = cmp.Or(talos, pinned)

	err = supported(ctx, talos, kubernetes)
	if err != nil {
		return err
	}

	endpoint, err := clusterEndpoint(ctx, cluster+".invalid")
	if err != nil {
		return err
	}

	_, err = ctl.
		WithExec([]string{
			"gen", "config", cluster, endpoint,
			"--talos-version", talos,
			"--kubernetes-version", strings.TrimPrefix(kubernetes, "v"),
			"--output-types", role,
			"--output", pathpkg.Join(out, role+".yaml"),
			"--with-docs=false",
			"--with-examples=false",
			"--config-patch", "@" + file,
		}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		WithExec([]string{
			"validate", "--config", pathpkg.Join(out, role+".yaml"), "--mode", "metal", "--strict",
		}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Sync(ctx)

	return err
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
// fleets, and .gitattributes, which says which is generated.
var nextFiles = declaration.Files{
	Inputs: []string{template.Files, fleet.Files, declaration.Attributes},
}

// Next fails when a cluster would not survive the next Talos release.
//
// The next release is the newest Talos tag of any kind, betas included, pinned
// in env.yaml and kept current by the git transformer. talosctl is built at that
// tag, and every Omni cluster template and Talos fleet is validated with it as
// Clusters and Fleets validate them with the pinned release, at that version:
// its Kubernetes support, and its machine configs, warnings treated as errors.
// So a deprecation or a Kubernetes cap in a coming release fails here before
// the release ships.
// +check
func (*TalosValidate) Next(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, nextFiles)
	if err != nil {
		return err
	}

	next, err := pinned(nextSetter)
	if err != nil {
		return err
	}

	ctl := nextTalosctl(next, src)

	templates, err := clusterTemplates(ctx, src)
	if err != nil {
		return err
	}

	var errs []error

	for path, t := range templates {
		at := *t

		at.Talos = next
		if serr := supported(ctx, next, at.Kubernetes); serr != nil {
			errs = append(errs, fmt.Errorf("%s at %s: %w", path, next, declaration.Explain(serr)))
		}

		if verr := validate(ctx, ctl, path, &at); verr != nil {
			errs = append(errs, fmt.Errorf("%s at %s: %w", path, next, declaration.Explain(verr)))
		}
	}

	fleets, err := fleet.Find(ctx, src)
	if err != nil {
		return err
	}

	for _, f := range fleets {
		for _, role := range fleet.Roles {
			nodes, err := f.RenderedFiles(ctx, src, role)
			if err != nil {
				return err
			}

			for _, file := range nodes {
				verr := validateNode(ctx, src, ctl, next, pathpkg.Base(f.Root), role, file)
				if verr != nil {
					errs = append(errs, fmt.Errorf("%s at %s: %w", file, next, declaration.Explain(verr)))
				}
			}
		}
	}

	return errors.Join(errs...)
}

// nextTalosctl builds talosctl at tag, as the talosctl module builds the pinned
// one, with src mounted as its working directory.
func nextTalosctl(tag string, src *dagger.Directory) *dagger.Container {
	const bin = "/usr/local/bin/talosctl"

	file := gotool.New(gotool.GolangOpts{Source: core.Git(compat.Repo).Tag(tag).Tree()}).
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

// validate renders and validates the machine configs of one template.
func validate(
	ctx context.Context, ctl *dagger.Container, path string, t *template.Template,
) error {
	endpoint, err := clusterEndpoint(ctx, t.Name+".invalid")
	if err != nil {
		return err
	}

	ctr, err := render(ctl, path, t, endpoint)
	if err != nil {
		return err
	}

	for _, config := range []string{"controlplane.yaml", "worker.yaml"} {
		ctr = ctr.WithExec([]string{
			"validate",
			"--config", pathpkg.Join(out, config),
			"--mode", "metal",
			"--strict",
		}, dagger.ContainerWithExecOpts{UseEntrypoint: true})
	}

	_, err = ctr.Sync(ctx)

	return err
}

// render renders a template's control plane and worker configs, and its
// talosconfig, into out with talosctl gen config, at the template's versions,
// for a cluster whose Kubernetes API is endpoint. The cluster, control plane
// and worker patches apply as Omni applies them, then extra, files in ctl, to
// every node.
func render(
	ctl *dagger.Container, path string, t *template.Template, endpoint string,
	extra ...string,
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

	return ctr.WithExec(args, dagger.ContainerWithExecOpts{UseEntrypoint: true}), nil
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
