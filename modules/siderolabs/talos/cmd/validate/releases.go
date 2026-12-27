// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/releases"

	"dagger/talos-validate/internal/dagger"
)

// releasesFiles is what Releases reads: the pins.
var releasesFiles = declaration.Files{Inputs: []string{releases.Files}}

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
// is tested on. Each is pinned on its own, in YAML or Go, so a release that moves one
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

		pins, err := releases.Read(ctx, treedirectory.Tree{Directory: src})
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

// follows returns the Talos release p pins, for a pin that follows the
// clusters': talosctl's binary, or the Talos image. It is false for any other
// pin.
func follows(p *releases.Pin) (release string, ok bool) {
	if p.Source == compat.Image {
		return p.Version, true
	}

	return compat.Talosctl(p.Source, p.Version)
}

// behind returns the files of the pins of the Talos repository, talosctl and
// the Talos image, and a finding for each that names no release or another
// release than the newest of the Talos repository's pins, or, where there are
// none, than the newest of talosctl's. It could not run when none of those pins
// names a release.
func behind(pins []releases.Pin) (examined []string, found []finding, err error) {
	newest, ctl := "", ""

	for i := range pins {
		p := &pins[i]
		if release, ok := compat.Talosctl(p.Source, p.Version); ok {
			ctl = newer(ctl, release)
		}

		if p.Source != compat.Repo+".git" {
			continue
		}

		examined = append(examined, p.File)

		tag := p.Version
		if !semver.IsValid(tag) {
			found = append(found, finding{
				p.File, rulePinIsNotARelease,
				fmt.Sprintf("%s pins %q, not a Talos release", p.Name, tag),
			})

			continue
		}

		newest = newer(newest, tag)
	}

	if len(examined) == 0 {
		newest = ctl
	}

	if newest == "" {
		return nil, nil, fmt.Errorf("no pin names a release of %s.git, the Talos the clusters run, "+
			"or of talosctl", compat.Repo)
	}

	for i := range pins {
		p := &pins[i]

		tag, ok := follows(p)
		if !ok {
			continue
		}

		examined = append(examined, p.File)

		if tag != newest {
			found = append(found, finding{
				p.File, ruleReleaseBehind,
				fmt.Sprintf("%s pins Talos %s, not %s, the newest the clusters pin", p.Name, tag, newest),
			})
		}
	}

	return examined, found, nil
}

// newer returns the newer of a and b, releases, of which a may be empty.
func newer(a, b string) string {
	if a == "" || semver.Compare(b, a) > 0 {
		return b
	}

	return a
}
