// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"go.yaml.in/yaml/v3"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/kustomize/internal/dagger"
	"dagger/kustomize/internal/dagger/clients/wolfi"
)

// functionAnnotation tells kustomize how to run a KRM function: from a container
// image, or as an executable.
const functionAnnotation = "config.kubernetes.io/function"

// Kustomizations returns the directories of the workspace's kustomizations that
// no other one builds on: building each of them builds every kustomization in
// the workspace, so none is left that nothing builds.
func (*Kustomize) Kustomizations(ctx context.Context, ws *dagger.Workspace) ([]string, error) {
	src := workspace.Sources(ws)
	files, err := kustomizationFiles(ctx, src)
	if err != nil {
		return nil, err
	}
	included := map[string]bool{}
	dirs := make([]string, 0, len(files))
	for _, file := range files {
		k, err := readKustomization(ctx, src, file)
		if err != nil {
			return nil, err
		}
		for _, d := range k.Dirs(path.Dir(file)) {
			included[d] = true
		}
		dirs = append(dirs, path.Dir(file))
	}
	dirs = slices.DeleteFunc(dirs, func(d string) bool { return included[d] })
	slices.Sort(dirs)
	return dirs, nil
}

// BuildKustomization runs kustomize build on the kustomization in dir, a directory in the
// workspace, and returns what it writes.
//
// A KRM function the build would run from the image of one of this workspace's
// functions runs from its source instead: built as its image is, and run as an
// executable. So the build checks the source, not whatever a registry holds
// under that name, and needs no container runtime. A function from any other
// image fails the build, since no container runtime is here.
func (m *Kustomize) BuildKustomization(
	ctx context.Context,
	ws *dagger.Workspace,
	// The kustomization's directory in the workspace, such as deploy/app.
	dir string,
) (string, error) {
	src := workspace.Sources(ws)
	functions, err := m.Functions(ctx, ws)
	if err != nil {
		return "", err
	}
	src, used, err := withFunctionsFromSource(ctx, src, functions)
	if err != nil {
		return "", err
	}
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return "", err
	}
	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: packages})
	for _, f := range used {
		bin, err := f.Binary()
		if err != nil {
			return "", err
		}
		ctr = ctr.WithFile(f.Paths.ExecPath, bin)
	}
	return ctr.
		WithMountedDirectory(mount, src).
		WithWorkdir(mount).
		WithExec([]string{kustomizeBin, verbBuild, "--enable-alpha-plugins", flagEnableExec, dir}).
		Stdout(ctx)
}

// withFunctionsFromSource returns src with every KRM function configuration a
// kustomization in it names set, as fromSource sets one, to run each function
// of functions from its source, and the functions it set, by name.
func withFunctionsFromSource(
	ctx context.Context, src *dagger.Directory, functions []*KrmFunction,
) (withFunctions *dagger.Directory, used map[string]*KrmFunction, err error) {
	files, err := kustomizationFiles(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	used = map[string]*KrmFunction{}
	for _, file := range files {
		k, err := readKustomization(ctx, src, file)
		if err != nil {
			return nil, nil, err
		}
		for _, plugin := range k.Plugins(path.Dir(file)) {
			contents, err := src.File(plugin).Contents(ctx)
			if err != nil {
				return nil, nil, fmt.Errorf("read %s: %w", plugin, err)
			}
			out, fns, err := fromSource(contents, functions)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", plugin, err)
			}
			if len(fns) == 0 {
				continue
			}
			src = src.WithNewFile(plugin, out)
			for _, f := range fns {
				used[f.Name] = f
			}
		}
	}
	return src, used, nil
}

// kustomizationFiles returns the workspace's kustomization files, by path.
func kustomizationFiles(ctx context.Context, src *dagger.Directory) ([]string, error) {
	var files []string
	for _, name := range kustomization.Files {
		found, err := src.Glob(ctx, "**/"+name)
		if err != nil {
			return nil, fmt.Errorf("find kustomizations: %w", err)
		}
		files = append(files, found...)
	}
	return files, nil
}

// readKustomization reads and parses the kustomization file at file in src.
func readKustomization(
	ctx context.Context, src *dagger.Directory, file string,
) (kustomization.Kustomization, error) {
	contents, err := src.File(file).Contents(ctx)
	if err != nil {
		return kustomization.Kustomization{}, fmt.Errorf("read %s: %w", file, err)
	}
	k, err := kustomization.Parse(contents)
	if err != nil {
		return kustomization.Kustomization{}, fmt.Errorf("parse %s: %w", file, err)
	}
	return k, nil
}

// fromSource returns contents, a KRM function's configuration, with each
// function that runs from the image of one of functions set to run that
// function's executable instead, and the functions it set. Contents with none
// come back as they are.
func fromSource(contents string, functions []*KrmFunction) (string, []*KrmFunction, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))
	var docs []*yaml.Node
	var used []*KrmFunction
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", nil, err
		}
		docs = append(docs, &doc)
		found, err := kyaml.NewRNode(&doc).
			Pipe(kyaml.Lookup("metadata", "annotations", functionAnnotation))
		if err != nil {
			return "", nil, err
		}
		if found == nil {
			continue
		}
		annotation := found.YNode()
		var spec struct {
			Container struct {
				Image string `yaml:"image"`
			} `yaml:"container"`
		}
		if err := yaml.Unmarshal([]byte(annotation.Value), &spec); err != nil {
			return "", nil, fmt.Errorf("parse %s: %w", functionAnnotation, err)
		}
		i := slices.IndexFunc(functions, func(f *KrmFunction) bool {
			return repositoryName(spec.Container.Image) == f.ImageName()
		})
		if spec.Container.Image == "" || i < 0 {
			continue
		}
		annotation.Value = "exec:\n  path: " + functions[i].Paths.ExecPath + "\n"
		annotation.Style = yaml.LiteralStyle
		used = append(used, functions[i])
	}
	if len(used) == 0 {
		return contents, nil, nil
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	for _, doc := range docs {
		if err := enc.Encode(doc); err != nil {
			return "", nil, err
		}
	}
	if err := enc.Close(); err != nil {
		return "", nil, err
	}
	return out.String(), used, nil
}

// repositoryName returns the last element of an image reference's repository,
// such as khres-git-git for ttl.sh/khres-git-git@sha256:..., or "" when image
// is not an image reference.
func repositoryName(image string) string {
	ref, err := name.ParseReference(image)
	if err != nil {
		return ""
	}
	return path.Base(ref.Context().RepositoryStr())
}
