// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/git/attributes/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/port"

	"dagger/talos-validate/internal/dagger"
)

// portsFiles is what Ports reads: the Go sources a port may be among,
// .gitattributes, which says which are generated, and the pins.
var portsFiles = declaration.Files{
	Inputs: []string{gomodule.GoSources, declaration.Attributes, khrespins.Files},
}

// Ports fails when Talos has changed a file a port copies since the release it was compared with.
//
// A Go file that ports Talos code names, in its mark, the Talos release it was
// compared with and the Talos files it ports. When the pins name another
// release, each file is compared at the two, and any that differs fails the
// check with Talos's own change to it: compare the port with it, bring the
// port up to date, then name the pinned release in the mark. A release that
// changed none of them passes.
// +check
func (*TalosValidate) Ports(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, portsFiles)
	if err != nil {
		return err
	}

	authored, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return err
	}

	ports, err := port.Find(ctx, authored)
	if err != nil {
		return err
	}

	if len(ports) == 0 {
		return nil
	}

	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return err
	}

	var errs []error

	for _, tag := range talosTags(pins) {
		for _, p := range ports {
			if err := unchanged(ctx, p, tag); err != nil {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}

// talosTags returns the Talos releases pins name, sorted.
func talosTags(pins []khrespins.Pin) []string {
	var tags []string

	for i := range pins {
		if pins[i].Setter == compat.Repo+".git" {
			tags = append(tags, pins[i].Tag())
		}
	}

	slices.Sort(tags)

	return slices.Compact(tags)
}

// unchanged fails when a Talos file p ports differs at release tag from the
// release p was compared with, with the patch between them.
func unchanged(ctx context.Context, p port.Port, tag string) error {
	if tag == p.Reviewed {
		return nil
	}

	at := func(release string) *dagger.Directory {
		return core.Git(compat.Repo).Tag(release).Tree().
			Filter(core.DirectoryFilterOpts{Include: p.Sources})
	}

	reviewed, pinned := at(p.Reviewed), at(tag)
	for _, source := range p.Sources {
		ok, err := reviewed.Exists(ctx, source)
		if err != nil {
			return err
		}

		if !ok {
			return fmt.Errorf("%s: Talos %s, which its mark names, has no %s", p.File, p.Reviewed, source)
		}
	}

	patch, err := pinned.Changes(reviewed).AsPatch().Contents(ctx)
	if err != nil {
		return err
	}

	if patch == "" {
		return nil
	}

	return fmt.Errorf("%s ports Talos %s, and Talos %s, which the pins name, changed what it "+
		"ports: compare the port with this change, bring it up to date, then name %s in its "+
		"mark:\n%s", p.File, p.Reviewed, tag, tag, patch)
}
