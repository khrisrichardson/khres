// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/layout"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"

	"dagger/kustomize/internal/dagger"
)

// Functions returns the pin transformers in source, in the order they run.
// source holds at least the files krmfunction.Inputs names, and the Go
// modules of each toolchain they find and of what its go.mod replaces.
//
// A pin transformer is a toolchain with a Transformer API in api/v1alpha1 and its
// KRM function in cmd/transform. It is built with the modules its go.mod replaces,
// and runs on the static runtime. Each runs after the functions its module depends on,
// so their pins are current when it reads them, then by name.
func (m *Kustomize) Functions(
	ctx context.Context, source *dagger.Directory,
) ([]*KrmFunction, error) {
	repo := workspace.Repository(source)

	apis, err := repo.Glob(ctx, layout.Dir("*/*/"+krmfunction.API+"/"))
	if err != nil {
		return nil, fmt.Errorf("find Transformer APIs: %w", err)
	}

	byRoot := map[string]*KrmFunction{}
	deps := map[string][]string{}

	for _, api := range apis {
		root := strings.TrimSuffix(strings.TrimSuffix(api, "/"), "/"+krmfunction.API)

		ok, err := repo.Exists(ctx, path.Join(root, krmfunction.Function, "main.go"))
		if err != nil || !ok {
			if err != nil {
				return nil, err
			}

			continue
		}

		f, replaced, err := m.load(ctx, repo, root)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", root, err)
		}

		f.API = strings.TrimSuffix(api, "/")
		byRoot[root], deps[root] = f, replaced
	}

	for root, f := range byRoot {
		for _, d := range deps[root] {
			if dep, ok := byRoot[d]; ok {
				f.After = append(f.After, dep.Name)
			}
		}
	}

	return ordered(byRoot, deps)
}

// Function returns the pin transformer named name, such as git/git.
func (m *Kustomize) Function(
	ctx context.Context, ws *dagger.Workspace, name string,
) (*KrmFunction, error) {
	functions, err := m.Functions(ctx, workspace.Sources(ws))
	if err != nil {
		return nil, err
	}

	for _, f := range functions {
		if f.Name == name {
			return f, nil
		}
	}

	return nil, fmt.Errorf("no pin transformer %q", name)
}

// load returns the function of the toolchain at root, and the toolchains its
// module replaces.
func (*Kustomize) load(
	ctx context.Context, repo *dagger.Directory, root string,
) (*KrmFunction, []string, error) {
	goMod, err := repo.File(path.Join(root, "go.mod")).Contents(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read go.mod: %w", err)
	}

	replaced, err := dependencies(root, goMod)
	if err != nil {
		return nil, nil, err
	}

	name, ok := layout.Project(root)
	if !ok {
		return nil, nil, fmt.Errorf("%s is in no project", root)
	}

	return &KrmFunction{
		Name:    name,
		Repo:    repo,
		Runtime: staticRuntime(),
		Paths:   transformerPaths("khres.dev/" + name),
		Modules: append([]string{root}, replaced...),
		Root:    root,
	}, replaced, nil
}

// dependencies returns the toolchains, by root, that the go.mod of the toolchain at
// root replaces with a local directory, itself left out. A transformer that caps its
// versions at a gitRef depends on git/git this way, which so runs, and writes the
// tags it resolves, before it. It parses the go.mod as a main module's, since a
// dependency's parse (modfile.ParseLax) drops the replace directives.
func dependencies(root, goMod string) ([]string, error) {
	mod, err := modfile.Parse("go.mod", []byte(goMod), nil)
	if err != nil {
		return nil, fmt.Errorf("parse go.mod: %w", err)
	}

	var replaced []string

	for _, r := range mod.Replace {
		if dir := path.Join(root, r.New.Path); r.New.Version == "" && dir != root {
			replaced = append(replaced, dir)
		}
	}

	slices.Sort(replaced)

	return replaced, nil
}

// ordered returns the functions so that each follows those its module replaces,
// and otherwise by name, or an error when they depend on each other in a cycle.
func ordered(byRoot map[string]*KrmFunction, deps map[string][]string) ([]*KrmFunction, error) {
	out := make([]*KrmFunction, 0, len(byRoot))
	done := map[string]bool{}
	waiting := func(root string) bool {
		return slices.ContainsFunc(deps[root], func(d string) bool {
			_, isFunction := byRoot[d]

			return isFunction && !done[d]
		})
	}

	for len(out) < len(byRoot) {
		next := ""

		for _, root := range slices.Sorted(maps.Keys(byRoot)) {
			if !done[root] && !waiting(root) {
				next = root

				break
			}
		}

		if next == "" {
			return nil, errors.New("the pin transformers' modules depend on each other in a cycle")
		}

		done[next] = true
		out = append(out, byRoot[next])
	}

	return out, nil
}

// Changes runs the function over source, with the credentials it may need, and
// returns what it changed.
func (f *KrmFunction) Changes(
	ctx context.Context,
	// The files the function reads and updates.
	source *dagger.Directory,
	// SSH private key for private git remotes.
	// +optional
	sshPrivateKey *dagger.Secret,
	// Docker config file for private registries.
	// +optional
	dockerConfig *dagger.File,
	// npm token for private packages.
	// +optional
	npmToken *dagger.Secret,
	// GitHub token, for a function that reads GitHub's API.
	// +optional
	githubToken *dagger.Secret,
	// The release-age floor's cutoff, an RFC 3339 time: a pin moves only to a
	// release published by then. Empty, every release qualifies.
	// +optional
	releasedBefore string,
) (*dagger.Changeset, error) {
	o, err := f.Outcome(ctx, source, sshPrivateKey, dockerConfig, npmToken, githubToken,
		releasedBefore)
	if err != nil {
		return nil, err
	}

	return o.Changes, nil
}

// Outcome runs the function over source, as Changes does, and returns what it
// changed and what it reported, such as why each pin it moved moved.
func (f *KrmFunction) Outcome(
	ctx context.Context,
	// The files the function reads and updates.
	source *dagger.Directory,
	// SSH private key for private git remotes.
	// +optional
	sshPrivateKey *dagger.Secret,
	// Docker config file for private registries.
	// +optional
	dockerConfig *dagger.File,
	// npm token for private packages.
	// +optional
	npmToken *dagger.Secret,
	// GitHub token, for a function that reads GitHub's API.
	// +optional
	githubToken *dagger.Secret,
	// The release-age floor's cutoff, an RFC 3339 time: a pin moves only to a
	// release published by then. Empty, every release qualifies.
	// +optional
	releasedBefore string,
) (*Outcome, error) {
	runtime := f.runtimeOr(nil)
	if releasedBefore != "" {
		runtime = runtime.WithEnvVariable(transform.ReleasedBeforeEnv, releasedBefore)
	}

	if sshPrivateKey != nil {
		runtime = runtime.WithMountedSecret("/root/.ssh/id_rsa", sshPrivateKey,
			dagger.ContainerWithMountedSecretOpts{Mode: 0o600})
	}

	if dockerConfig != nil {
		runtime = runtime.WithMountedFile("/root/.docker/config.json", dockerConfig)
	}

	if npmToken != nil {
		runtime = runtime.WithSecretVariable("NPM_TOKEN", npmToken)
	}

	if githubToken != nil {
		runtime = runtime.WithSecretVariable("GH_TOKEN", githubToken)
	}

	return f.runIn(ctx, runtime, source)
}

// ImageName is the function's image repository name, such as khres-git-git.
func (f *KrmFunction) ImageName() string {
	return "khres-" + strings.ReplaceAll(f.Name, "/", "-")
}

// PublishAll pushes every pin transformer's image to registry, as
// registry/khres-<org>-<project>:tag, and returns their references by digest.
// Given a cosign key or an OIDC identity token, it also signs each image and
// attaches the three signed attestations Publish does, SBOM, CBOM and VEX,
// unless, as Publish finds, the image already carries them.
//
// A release tag, such as v0.2.0, is written last, and only once every image
// has been pushed, signed and attested: each image is published first under
// its candidate tag, the version when one is given, and only then is the
// release tag written to each, after every one is found free or already
// naming its image. An image that fails leaves the release tag unwritten on
// all of them, so a rerun of the release starts clean.
func (m *Kustomize) PublishAll(
	ctx context.Context,
	ws *dagger.Workspace,
	// The registry and namespace to push to, such as ghcr.io/owner or ttl.sh.
	registry string,
	// The tag to push, such as a commit, or 1h on ttl.sh.
	tag string,
	// A cosign private key to sign the images with.
	// +optional
	signingKey *dagger.Secret,
	// The password of the signing key.
	// +optional
	signingPassword *dagger.Secret,
	// An OIDC identity token to sign the images keyless with.
	// +optional
	identityToken *dagger.Secret,
	// The user to push the images and their signatures as.
	// +optional
	registryUsername string,
	// The password or token of registryUsername.
	// +optional
	registryPassword *dagger.Secret,
	// The version to give the workspace's modules the functions are built from,
	// which a build from a directory leaves unknown: a Go module version, such
	// as the pseudo-version of the commit built.
	// +optional
	version string,
) ([]string, error) {
	functions, err := m.Functions(ctx, workspace.Sources(ws))
	if err != nil {
		return nil, err
	}

	release := releaseTag.MatchString(tag)

	first := tag
	if release {
		first = candidateTag(tag, version)
	}
	// The images are published at once, since none depends on another, and
	// returned in the order the functions run.
	refs := make([]string, len(functions))

	err = each(functions, func(i int, f *KrmFunction) (err error) {
		refs[i], err = f.Publish(ctx, nil, registry+"/"+f.ImageName()+":"+first,
			signingKey, signingPassword, identityToken, registryUsername, registryPassword,
			version)

		return err
	})
	if err != nil {
		return nil, err
	}

	if release {
		if err := tagRelease(ctx, functions, refs, tag, registryUsername,
			registryPassword); err != nil {
			return nil, err
		}
	}

	return refs, nil
}

// each calls do for every function at once, and returns a failure for each
// function whose call failed, in the order of their names.
func each(functions []*KrmFunction, do func(int, *KrmFunction) error) error {
	var (
		mu   sync.Mutex
		errs []error
		wg   sync.WaitGroup
	)

	for i, f := range functions {
		wg.Go(func() {
			if err := do(i, f); err != nil {
				mu.Lock()

				errs = append(errs, fmt.Errorf("%s: %w", f.Name, err))
				mu.Unlock()
			}
		})
	}

	wg.Wait()
	slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })

	return errors.Join(errs...)
}
