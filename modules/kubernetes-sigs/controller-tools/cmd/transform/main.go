// Package main is a Dagger module that writes the workspace's
// CustomResourceDefinitions from their Go types with controller-gen.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/proxy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/controller-gen-transform/internal/dagger"
	controllergen "dagger/controller-gen-transform/internal/dagger/clients/controller-gen"
)

// ControllerGenTransform writes the workspace's CustomResourceDefinitions.
type ControllerGenTransform struct{}

const (
	// apiMarker is the file kubebuilder keeps an API version's group and version
	// in, one in the package of each.
	apiMarker = "groupversion_info.go"
	// crdFile matches the file controller-gen writes a CustomResourceDefinition
	// to, named <group>_<plural>.yaml, where a group is a domain name.
	crdFile = "*.*_*.yaml"
	// directive starts a line that runs controller-gen in its package.
	directive = `^//go:generate controller-gen `
	// binary is where the controller-gen module's container has controller-gen,
	// and onPath where a Go container finds it.
	binary = "/usr/bin/controller-gen"
	onPath = "/usr/local/bin/controller-gen"
	// mount is where the golang module mounts its source.
	mount = "/mnt"
)

// crdsFiles is what Crds reads, the Go modules whose types controller-gen reads
// .gitattributes, which says which Go files are generated, and the update policy, which
// says where Go reads modules, and the CRDs it writes, each beside the API version it is of.
var crdsFiles = declaration.Files{
	Inputs: []string{
		declaration.AttributesFiles, module.GoSources, module.GoMods, module.GoSums,
		proxy.File,
	},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Beside: "**/" + apiMarker, Paths: []string{crdFile},
	}},
}

// Crds writes every CustomResourceDefinition from its Go types.
//
// It runs go generate, with the pinned controller-gen on the PATH, in each
// package that has a //go:generate controller-gen directive. Its stale check
// fails when a committed CRD no longer matches the types it is of. It fails
// when it finds no directive, and when one writes anywhere but beside a
// groupversion_info.go.
// +generate
func (*ControllerGenTransform) Crds(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, crdsFiles, &cs, &err)

	source := crdsFiles.Source(ws)

	packages, err := directed(ctx, source)
	if err != nil {
		return nil, err
	}

	if len(packages) == 0 {
		return nil, errors.New("found no //go:generate controller-gen directive: mend the search, " +
			"or, when the workspace holds none, add crds to this module's generate.skip in dagger.toml")
	}

	markers, err := source.Glob(ctx, "**/"+apiMarker)
	if err != nil {
		return nil, err
	}

	g, err := toolchain(ctx, source)
	if err != nil {
		return nil, err
	}

	controllerGen := controllergen.New().Ctr().File(binary)
	changes := make([]*dagger.Changeset, len(packages))
	errs := make([]error, len(packages))

	var wg sync.WaitGroup
	for i, pkg := range packages {
		wg.Go(func() {
			changes[i] = g.WithWorkDir(pkg).Ctr().
				WithFile(onPath, controllerGen).
				WithExec([]string{"go", "generate", "."}).
				Directory(mount).
				Changes(source)

			added, err := changes[i].AddedPaths(ctx)
			if err == nil {
				err = misplaced(added, markers)
			}

			if err != nil {
				errs[i] = fmt.Errorf("%s: %w", pkg, err)
			}
		})
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return source.Changes(source).WithChangesets(changes).Sync(ctx)
}

// misplaced returns an error for each file of written, the paths controller-gen
// added, that is not beside one of markers, the files that mark an API version.
// The files this module writes are known before it runs only by where those are.
func misplaced(written, markers []string) error {
	var errs []error

	for _, file := range written {
		// A directory's path ends in a slash.
		if strings.HasSuffix(file, "/") ||
			slices.Contains(markers, path.Join(path.Dir(file), apiMarker)) {
			continue
		}

		errs = append(errs, fmt.Errorf("controller-gen wrote %s, which is not beside a %s: "+
			"keep each CRD in the package of its API version, with output:crd:dir=. "+
			"in the directive", file, apiMarker))
	}

	return errors.Join(errs...)
}

// directed returns the packages of source with a hand-written file that holds
// a controller-gen directive, each once. Generated code, such as the SDK's
// copies of a module's sources, holds none of its own.
func directed(ctx context.Context, source *dagger.Directory) ([]string, error) {
	authored, err := attributesdirectory.WithoutGenerated(ctx, source)
	if err != nil {
		return nil, err
	}

	hits, err := authored.Search(ctx, directive, dagger.DirectorySearchOpts{
		Globs: []string{module.GoSources},
	})
	if err != nil {
		return nil, fmt.Errorf("find controller-gen directives: %w", err)
	}

	var packages []string

	for i := range hits {
		file, err := hits[i].FilePath(ctx)
		if err != nil {
			return nil, err
		}

		packages = append(packages, path.Dir(file))
	}

	slices.Sort(packages)

	return slices.Compact(packages), nil
}
