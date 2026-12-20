// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"path"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"

	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// A patchAt is a targeted patch of the kustomization file it is in.
type patchAt struct {
	file  string
	patch kustomization.Patch
}

// patchChanges records, for each targeted patch some build reaches, whether
// any build it reaches changes without it. kustomize builds without an error
// when a patch's target selects nothing, so only a build without the patch
// tells whether it does anything.
type patchChanges struct {
	// order is each patch in the order a build first reached it.
	order []patchAt
	// changed is whether a build without the patch differs, for each patch
	// reached.
	changed map[patchAt]bool
}

// compare builds root, whose build gave output, without each targeted patch of
// every kustomization it builds on, its own included, and records which of them
// change it. A patch already known to change a build is not built again. A
// build without the patch that kustomize rejects differs from one that built,
// so the patch changes it.
func (c *patchChanges) compare(
	ctx context.Context, k *kustomize.Kustomize, src *core.Directory, root, output string,
) error {
	files, err := reached(ctx, src, root)
	if err != nil {
		return err
	}

	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		patches, err := kustomization.TargetedPatches(contents)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}

		for _, p := range patches {
			at := patchAt{file: file, patch: p}
			if c.changed[at] {
				continue
			}

			if _, seen := c.changed[at]; !seen {
				c.order = append(c.order, at)
			}

			changes, err := changesBuild(ctx, k, src, root, output, at, contents)
			if err != nil {
				return err
			}

			c.changed[at] = changes
		}
	}

	return nil
}

// unchanged returns each patch reached that changes no build reaching it, in
// the order builds first reached them.
func (c *patchChanges) unchanged() []patchAt {
	var out []patchAt

	for _, at := range c.order {
		if !c.changed[at] {
			out = append(out, at)
		}
	}

	return out
}

// changesBuild reports whether root, whose build gave output, builds otherwise
// without the patch at, whose kustomization file holds contents.
func changesBuild(
	ctx context.Context, k *kustomize.Kustomize, src *core.Directory,
	root, output string, at patchAt, contents string,
) (bool, error) {
	without, err := kustomization.WithoutPatch(contents, at.patch)
	if err != nil {
		return false, fmt.Errorf("%s: %w", at.file, err)
	}

	got, err := k.BuildKustomization(ctx, src.WithNewFile(at.file, without), root)
	if _, rejected := rejection(err); rejected {
		return true, nil
	}

	if err != nil {
		return false, err
	}

	return got != output, nil
}

// reached returns the kustomization files of src that a build of root builds
// on, root's own first, each once: root's, then those of the directories each
// names, as kustomization.Dirs reads them.
func reached(ctx context.Context, src *core.Directory, root string) ([]string, error) {
	var files []string

	seen := map[string]bool{}
	dirs := []string{root}

	for len(dirs) > 0 {
		dir := dirs[0]
		dirs = dirs[1:]

		if seen[dir] {
			continue
		}

		seen[dir] = true

		file, err := kustomizationFile(ctx, src, dir)
		if err != nil {
			return nil, err
		}

		if file == "" {
			continue
		}

		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		k, err := kustomization.Parse(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		files = append(files, file)
		dirs = append(dirs, k.Dirs(dir)...)
	}

	return files, nil
}

// kustomizationFile returns the kustomization file of dir in src, by the
// names kustomize reads one from, or "" when dir has none.
func kustomizationFile(ctx context.Context, src *core.Directory, dir string) (string, error) {
	for _, name := range kustomization.Files {
		file := path.Join(dir, name)

		ok, err := src.Exists(ctx, file)
		if err != nil {
			return "", err
		}

		if ok {
			return file, nil
		}
	}

	return "", nil
}
