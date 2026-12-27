// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	krmfunction "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"

	"dagger/kustomize/internal/dagger"
)

// Functions returns every KRM function of the workspace, in the order they
// run: a main package, not a Dagger module, that imports the framework, as
// krmfunction.Find finds it, named by its Go module's path. source holds at
// least the files krmfunction.Inputs names, and the Go modules of each
// function they find and of what its go.mod replaces.
//
// A function is built with the modules its go.mod replaces, and runs on the
// static runtime. Each runs after the functions its module depends on, so
// their pins are current when it reads them, then by name. One that serves a
// config API names it in API; whether it moves pins is what Claims says.
func (m *Kustomize) Functions(
	ctx context.Context, source *dagger.Directory,
) ([]*KrmFunction, error) {
	repo := source.Filter(dagger.DirectoryFilterOpts{Exclude: krmfunction.BuildExcludes})

	found, err := krmfunction.Find(ctx, directory.Tree{Directory: repo})
	if err != nil {
		return nil, fmt.Errorf("find the KRM functions: %w", err)
	}

	byRoot := map[string]*KrmFunction{}
	deps := map[string][]string{}

	for i := range found {
		fn := &found[i]

		f, replaced, err := m.load(ctx, repo, fn)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fn.Module, err)
		}

		byRoot[fn.Module], deps[fn.Module] = f, replaced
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

// Function returns the KRM function named name, its Go module's path, such as
// example.com/tools/git.
func (m *Kustomize) Function(
	ctx context.Context, ws *dagger.Workspace, name string,
) (*KrmFunction, error) {
	functions, err := m.Functions(ctx, declaration.Sources(ws))
	if err != nil {
		return nil, err
	}

	for _, f := range functions {
		if f.Name == name {
			return f, nil
		}
	}

	return nil, fmt.Errorf("no KRM function %q", name)
}

// load returns the KRM function fn, and the directories of the modules its
// module replaces.
func (*Kustomize) load(
	ctx context.Context, repo *dagger.Directory, fn *krmfunction.Function,
) (*KrmFunction, []string, error) {
	goMod, err := repo.File(path.Join(fn.Module, "go.mod")).Contents(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read go.mod: %w", err)
	}

	replaced, err := dependencies(fn.Module, goMod)
	if err != nil {
		return nil, nil, err
	}

	main, err := filepath.Rel(fn.Module, fn.Main)
	if err != nil {
		return nil, nil, fmt.Errorf("place %s in its module: %w", fn.Main, err)
	}

	return &KrmFunction{
		Name:    fn.Path,
		Repo:    repo,
		Runtime: staticRuntime(),
		Paths:   transformerPaths(fn.Path, filepath.ToSlash(main)),
		Modules: append([]string{fn.Module}, replaced...),
		Root:    fn.Module,
		Main:    fn.Main,
		API:     fn.API,
		Group:   fn.Group,
	}, replaced, nil
}

// dependencies returns the directories of the modules that the go.mod of the
// module at root replaces with a local directory, itself left out. A
// transformer that caps its versions at a git reference depends on git's this
// way, which so runs, and writes the tags it resolves, before it. It parses
// the go.mod as a main module's, since a dependency's parse (modfile.ParseLax)
// drops the replace directives.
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
			return nil, errors.New("the KRM functions' modules depend on each other in a cycle")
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
	// The workspace's update rules, a JSON object of what the pins of each setter may
	// move to: a SemVer range, allowedVersions; preReleases, true to admit those; and
	// releasedBefore, a cutoff of their own. A setter with none, as every one is
	// without it, moves as its source does by default. It is keyed by setter, so it
	// goes away with the setters.
	// +optional
	updateRules string,
) (*dagger.Changeset, error) {
	o, err := f.Outcome(ctx, source, sshPrivateKey, dockerConfig, npmToken, githubToken,
		releasedBefore, updateRules)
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
	// The workspace's update rules, a JSON object of what the pins of each setter may
	// move to: a SemVer range, allowedVersions; preReleases, true to admit those; and
	// releasedBefore, a cutoff of their own. A setter with none, as every one is
	// without it, moves as its source does by default. It is keyed by setter, so it
	// goes away with the setters.
	// +optional
	updateRules string,
) (*Outcome, error) {
	return f.runIn(ctx, f.credentialed(sshPrivateKey, dockerConfig, npmToken, githubToken,
		releasedBefore, updateRules), source)
}

// Attempt runs the function over source, as Outcome does, and returns what it
// reported even when it failed, as when one source of its pins could not be read:
// its Failure then says why, and it has no changes.
//
// A failed attempt is an answer like any other, so it is kept for one session
// only: the next session asks the sources again.
// +cache="session"
func (f *KrmFunction) Attempt(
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
	// The workspace's update rules, a JSON object of what the pins of each setter may
	// move to: a SemVer range, allowedVersions; preReleases, true to admit those; and
	// releasedBefore, a cutoff of their own. A setter with none, as every one is
	// without it, moves as its source does by default. It is keyed by setter, so it
	// goes away with the setters.
	// +optional
	updateRules string,
) (*Attempt, error) {
	return f.tried(ctx, f.credentialed(sshPrivateKey, dockerConfig, npmToken, githubToken,
		releasedBefore, updateRules), source)
}

// credentialed returns the function's runtime with the credentials given and the
// release-age floor's cutoff and the update rules, each when it is set.
func (f *KrmFunction) credentialed(
	sshPrivateKey *dagger.Secret, dockerConfig *dagger.File, npmToken, githubToken *dagger.Secret,
	releasedBefore, updateRules string,
) *dagger.Container {
	runtime := f.runtimeOr(nil)
	if releasedBefore != "" {
		runtime = runtime.WithEnvVariable(transform.ReleasedBeforeEnv, releasedBefore)
	}

	if updateRules != "" {
		runtime = runtime.WithEnvVariable(transform.UpdateRulesEnv, updateRules)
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

	return runtime
}

// ImageName is the function's image repository name: prefix, then the
// function's module path below within, each slash a dash. Given within
// example.com/tools and prefix tools-, the function of the module
// example.com/tools/git/git is tools-git-git.
func (f *KrmFunction) ImageName(
	// The module path the name is made from the rest of, such as
	// example.com/tools. Empty, or not above the function's module path, the
	// whole path is.
	// +optional
	within string,
	// The prefix of the name, such as tools-.
	// +optional
	prefix string,
) string {
	name := f.Name
	if rest, ok := strings.CutPrefix(name, within+"/"); within != "" && ok {
		name = rest
	}

	return prefix + strings.ReplaceAll(name, "/", "-")
}

// ImageReferences returns the reference by digest PublishAll gives each KRM function's
// image, registry/<name>@<digest>, in the order the functions run, and pushes nothing.
// Asked on another machine than the one that publishes, it says what PublishAll is to
// expect.
func (m *Kustomize) ImageReferences(
	ctx context.Context,
	ws *dagger.Workspace,
	// The registry and namespace of the images, such as ghcr.io/owner.
	registry string,
	// The module path each image's name is made from the rest of, as
	// ImageName takes it.
	// +optional
	within string,
	// The prefix of each image's name, as ImageName takes it.
	// +optional
	prefix string,
) ([]string, error) {
	functions, err := m.Functions(ctx, declaration.Sources(ws))
	if err != nil {
		return nil, err
	}

	return references(ctx, functions, registry, within, prefix)
}

// references returns the reference by digest of the image of each of functions, as
// ImageReferences gives them.
func references(
	ctx context.Context, functions []*KrmFunction, registry, within, prefix string,
) ([]string, error) {
	refs := make([]string, len(functions))

	err := each(functions, func(i int, f *KrmFunction) error {
		digest, err := f.Digest(ctx, nil)
		refs[i] = registry + "/" + f.ImageName(within, prefix) + "@" + digest

		return err
	})
	if err != nil {
		return nil, err
	}

	return refs, nil
}

// PublishAll pushes every KRM function's image to registry, as
// registry/<name>:tag, where <name> is the one ImageName gives it from within
// and prefix, and returns their references by digest.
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
//
// Given expected, what ImageReferences returned on another machine, it pushes nothing
// unless its own build of every image has the digest expected of it. An image that two
// machines build differently is not reproducible, and nobody could rebuild it from
// the source to check it.
func (m *Kustomize) PublishAll(
	ctx context.Context,
	ws *dagger.Workspace,
	// The registry and namespace to push to, such as ghcr.io/owner or ttl.sh.
	registry string,
	// The tag to push, such as a commit, or 1h on ttl.sh.
	tag string,
	// The module path each image's name is made from the rest of, as
	// ImageName takes it.
	// +optional
	within string,
	// The prefix of each image's name, as ImageName takes it.
	// +optional
	prefix string,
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
	// The references by digest the images are to have, all of them, as
	// ImageReferences returned them.
	// +optional
	expected []string,
) ([]string, error) {
	functions, err := m.Functions(ctx, declaration.Sources(ws))
	if err != nil {
		return nil, err
	}

	if len(expected) > 0 {
		built, buildErr := references(ctx, functions, registry, within, prefix)
		if buildErr != nil {
			return nil, buildErr
		}

		if differ := unexpected(built, expected); differ != nil {
			return nil, differ
		}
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
		refs[i], err = f.Publish(ctx, nil, registry+"/"+f.ImageName(within, prefix)+":"+first,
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

// errUnexpected is why PublishAll pushes no image.
var errUnexpected = errors.New("this build and the expected one differ, so nothing is published")

// unexpected fails when built and expected, references by digest, are not the same ones,
// in any order. It names each that only one of them has.
func unexpected(built, expected []string) error {
	var only []string

	for _, ref := range built {
		if !slices.Contains(expected, ref) {
			only = append(only, "built, not expected: "+ref)
		}
	}

	for _, ref := range expected {
		if !slices.Contains(built, ref) {
			only = append(only, "expected, not built: "+ref)
		}
	}

	if len(only) == 0 {
		return nil
	}

	slices.Sort(only)

	return fmt.Errorf("%w:\n%s", errUnexpected, strings.Join(only, "\n"))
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
