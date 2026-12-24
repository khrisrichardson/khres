// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/port"

	"dagger/talos-validate/internal/dagger"
)

// portsFiles is what Ports reads: the Go sources a port may be among,
// .gitattributes, which says which are generated, and the pins.
var portsFiles = declaration.Files{
	Inputs: []string{gomodule.GoSources, declaration.AttributesFiles, khrespins.Files},
}

// Ports fails when Talos has changed a file a port copies since the release it was compared with.
//
// A Go file that ports Talos code names, in its mark, the Talos release it was
// compared with and the Talos files it ports. When the pins name another
// release, each file is compared at the two, and any that differs fails the
// check with Talos's own change to it: compare the port with it, bring the
// port up to date, then name the pinned release in the mark. A release that
// changed none of them passes. Its receipt examines each port, and finds each
// whose files Talos changed, and each whose mark names a file its release
// lacks. A workspace with no port, or pins that name no Talos release,
// examined nothing, which could not run.
// +check
func (*TalosValidate) Ports(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "talos-validate ports", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, portsFiles)
		if err != nil {
			return err
		}

		return ports(ctx, src, run)
	})
}

// ports fills run with each port of src, and each that a Talos release the
// pins name has left behind, and returns why it could not run, if it could not.
func ports(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	authored, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return err
	}

	found, err := port.Find(ctx, authored)
	if err != nil {
		return err
	}

	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return err
	}

	tags := talosTags(pins)
	if len(tags) == 0 {
		return errors.New("the pins name no Talos release to compare the ports with")
	}

	examined := make([]string, 0, len(found))

	var behind []finding

	for _, p := range found {
		examined = append(examined, p.File)

		for _, tag := range tags {
			changed, err := unchanged(ctx, p, tag)
			if err != nil {
				return err
			}

			behind = append(behind, changed...)
		}
	}

	outcome.Reported(run, outcome.KindFile, examined...)
	judge(run, behind)

	return nil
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

// unchanged returns no finding when no Talos file p ports differs at release
// tag from the release p was compared with, and otherwise one with the patch
// between them, or one naming a file the compared release lacks.
func unchanged(ctx context.Context, p port.Port, tag string) ([]finding, error) {
	if tag == p.Reviewed {
		return nil, nil
	}

	at := func(release string) *dagger.Directory {
		return core.Git(compat.Repo).Tag(release).Tree().
			Filter(core.DirectoryFilterOpts{Include: p.Sources})
	}

	reviewed, pinned := at(p.Reviewed), at(tag)
	for _, source := range p.Sources {
		ok, err := reviewed.Exists(ctx, source)
		if err != nil {
			return nil, err
		}

		if !ok {
			return []finding{markMissing(p, source)}, nil
		}
	}

	patch, err := pinned.Changes(reviewed).AsPatch().Contents(ctx)
	if err != nil {
		return nil, err
	}

	if patch == "" {
		return nil, nil
	}

	return []finding{portBehind(p, tag, patch)}, nil
}

// markMissing returns the finding that p's mark names source, which the Talos
// release it names lacks.
func markMissing(p port.Port, source string) finding {
	return finding{
		file: p.File, rule: "mark-names-missing-file",
		message: fmt.Sprintf("Talos %s, which its mark names, has no %s", p.Reviewed, source),
	}
}

// portBehind returns the finding that Talos tag, which the pins name, changed
// what p ports since the release p names, with patch, the change.
func portBehind(p port.Port, tag, patch string) finding {
	return finding{
		file: p.File, rule: "port-behind-release",
		message: fmt.Sprintf("ports Talos %s, and Talos %s, which the pins name, changed what it "+
			"ports: compare the port with this change, bring it up to date, then name %s in its "+
			"mark:\n%s", p.Reviewed, tag, tag, patch),
	}
}
