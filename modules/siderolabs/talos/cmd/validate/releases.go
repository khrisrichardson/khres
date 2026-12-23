// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"

	"dagger/talos-validate/internal/dagger"
)

// talosImage is the setter of the Talos image a cluster boots from inside Dagger.
const talosImage = "ghcr.io/siderolabs/talos"

// releasesFiles is what Releases reads: the pins.
var releasesFiles = declaration.Files{Inputs: []string{khrespins.Files}}

// Rules of the releases check's receipt.
const (
	rulePinIsNotARelease = "pin-is-not-a-release"
	ruleReleaseBehind    = "release-behind"
)

// Releases fails when talosctl or the boot image is not the clusters' newest Talos.
//
// The boot image is the Talos image a cluster boots from inside Dagger. The
// clusters may run different Talos releases, each pinned by the Talos
// repository's tags; talosctl and the boot image follow the newest of them,
// since talosctl manages older releases and the boot image is what that release
// is tested on. Each is pinned by its own setter, so a release that moves one
// before the others fails here rather than in a boot. Its receipt examines the
// file of each such pin, and finds each pin of the Talos repository that names
// no release, and each pin of talosctl or the image that is behind or ahead of
// the newest. Pins that name no Talos release could not run.
// +check
func (*TalosValidate) Releases(ctx context.Context, ws *dagger.Workspace) error {
	return keep(ctx, "talos-validate releases", func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, releasesFiles)
		if err != nil {
			return err
		}

		pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: src})
		if err != nil {
			return err
		}

		examined, found, err := behind(pins)
		if err != nil {
			return err
		}

		outcome.Reported(run, outcome.KindFile, examined...)
		judge(run, found)

		return nil
	})
}

// behind returns the files of the pins of the Talos repository, talosctl and
// the Talos image, and a finding for each that names no release or another
// release than the newest of the Talos repository's pins. It could not run when
// none of those pins names a release.
func behind(pins []khrespins.Pin) (examined []string, found []finding, err error) {
	newest := ""

	for i := range pins {
		p := &pins[i]
		if p.Setter != compat.Repo+".git" {
			continue
		}

		examined = append(examined, p.File)

		tag := p.Tag()
		if !semver.IsValid(tag) {
			found = append(found, finding{
				p.File, rulePinIsNotARelease,
				fmt.Sprintf("%s pins %q, not a Talos release", p.Key, tag),
			})

			continue
		}

		if newest == "" || semver.Compare(tag, newest) > 0 {
			newest = tag
		}
	}

	if newest == "" {
		return nil, nil, fmt.Errorf("no pin names a release of %s.git, the Talos the clusters run",
			compat.Repo)
	}

	for i := range pins {
		p := &pins[i]
		if p.Setter != talosImage && !strings.HasPrefix(p.Setter, compat.Repo+"/releases/") {
			continue
		}

		examined = append(examined, p.File)

		if tag := p.Tag(); tag != newest {
			found = append(found, finding{
				p.File, ruleReleaseBehind,
				fmt.Sprintf("%s pins Talos %s, not %s, the newest the clusters pin", p.Key, tag, newest),
			})
		}
	}

	return examined, found, nil
}
